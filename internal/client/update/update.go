package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/hcd233/aris-maas/internal/client/atomicfile"
	"github.com/hcd233/aris-maas/internal/client/executable"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// Options aris update 运行参数；In/Out/BaseURL/BinaryPath/HTTPClient 为空时使用默认实现
type Options struct {
	Current           string
	Interactive, JSON bool
	In                io.Reader
	Out               io.Writer
	BaseURL           string
	BinaryPath        string
	HTTPClient        *http.Client
}

type updateReport struct {
	Previous string `json:"previous"`
	Version  string `json:"version"`
	Updated  bool   `json:"updated"`
	Path     string `json:"path,omitempty"`
}

// Run 将当前 aris 二进制更新到最新 release；已是最新时只提示不下载
func Run(ctx context.Context, opts Options) error {
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	base, err := resolveBaseURL(opts.BaseURL)
	if err != nil {
		return err
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = newHTTPClient(constant.ArisClientUpdateDownloadTimeout)
	}

	// 显式更新命令容忍慢网络：探测预算与下载预算同量级，使用中检查才用 1.5s
	probeCtx, cancelProbe := context.WithTimeout(ctx, constant.ArisClientUpdateProbeTimeout)
	defer cancelProbe()

	latest, err := Latest(probeCtx, base, hc)
	if err != nil {
		return err
	}
	if IsUpToDate(latest, opts.Current) {
		if opts.JSON {
			return ui.JSONEncoder(out).Encode(updateReport{Previous: opts.Current, Version: opts.Current})
		}
		_, err = fmt.Fprintf(out, constant.ClientUpdateUpdateHeading+i18n.T(constant.UpdateMsgUpToDate), opts.Current)
		return err
	}

	// 先探测目标目录可写再下载：否则系统级安装（/usr/local/bin 等）会白等一次 64MB 下载，
	// 最后才在 CreateTemp 处报 permission denied。
	targetPath := opts.BinaryPath
	if targetPath == constant.ClientUpdateDefaultBinaryPath {
		targetPath, err = executable.Path()
		if err != nil {
			return err
		}
	}
	if err := ensureWritableDir(filepath.Dir(targetPath)); err != nil {
		return err
	}

	var binary []byte
	title := fmt.Sprintf(i18n.T(constant.UpdateMsgDownloading), latest)
	progress := out
	if !opts.Interactive {
		progress = io.Discard
	}
	err = ui.RunWithProgress(
		ctx,
		in,
		progress,
		title,
		func(ctx context.Context, report func(int64, int64)) error {
			archive, downloadErr := downloadAsset(ctx, base, hc, report)
			if downloadErr != nil {
				return downloadErr
			}
			if verifyErr := verifyChecksum(ctx, base, hc, archive); verifyErr != nil {
				return verifyErr
			}
			binary, downloadErr = extractBinary(archive)
			return downloadErr
		},
	)
	if err != nil {
		return err
	}

	if err := atomicfile.Write(targetPath, binary, constant.ArisClientUpdateBinaryMode); err != nil {
		return err
	}
	if opts.JSON {
		return ui.JSONEncoder(out).Encode(updateReport{Previous: opts.Current, Version: latest, Updated: true, Path: targetPath})
	}
	_, err = fmt.Fprintf(out, constant.ClientUpdateUpdateHeading+i18n.T(constant.UpdateMsgUpdated), opts.Current, latest, ui.Code(targetPath))
	return err
}

// Latest 解析最新 release tag：HEAD 资产地址，逐跳查找包含版本号的重定向地址。
// 超时由调用方通过 ctx 控制（使用中检查 1.5s，aris update 30s）。
func Latest(ctx context.Context, base string, hc *http.Client) (string, error) {
	asset, err := assetName()
	if err != nil {
		return constant.ClientUpdateNoVersion, err
	}
	return latestAsset(ctx, hc, base+constant.ClientPathSeparator+asset)
}

func latestAsset(ctx context.Context, hc *http.Client, target string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, http.NoBody)
	if err != nil {
		return constant.ClientUpdateNoVersion, ierr.New(ierr.ErrBadRequest, i18n.T(constant.UpdateMsgCreateProbe))
	}
	var tag string
	client := *hc
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if err := validateRedirect(next, via); err != nil {
			return err
		}
		var redirectErr error
		if hc.CheckRedirect != nil {
			redirectErr = hc.CheckRedirect(next, via)
			if redirectErr != nil && !errors.Is(redirectErr, http.ErrUseLastResponse) {
				return redirectErr
			}
			if err := validateRedirect(next, via); err != nil {
				return err
			}
		}
		candidate := tagFromURL(next.URL)
		if _, ok := parseVersion(candidate); ok {
			tag = candidate
			return http.ErrUseLastResponse
		}
		return redirectErr
	}
	resp, err := client.Do(req)
	if err != nil {
		return constant.ClientUpdateNoVersion, requestFailure(err, i18n.T(constant.UpdateMsgProbeFailed))
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // best-effort close

	if tag == constant.ClientUpdateNoVersion {
		return constant.ClientUpdateNoVersion, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgUnknownVersion))
	}
	return tag, nil
}

func validateRedirect(next *http.Request, via []*http.Request) error {
	if len(via) >= constant.ArisClientUpdateMaxRedirects {
		return sourceFailure(i18n.T(constant.UpdateMsgRedirectLimit))
	}
	previous := via[len(via)-constant.ClientUpdateLastRequestOffset].URL
	if previous.Scheme == constant.ArisClientSchemeHTTPS && next.URL.Scheme != constant.ArisClientSchemeHTTPS {
		return rejectSource(next.URL)
	}
	return validateBaseURL(next.URL.Scheme + constant.URLSchemeSeparator + next.URL.Host)
}

// assetName 当前平台对应的 release 资产名；不支持的平台返回错误
func assetName() (string, error) {
	supportedOS := runtime.GOOS == constant.ArisClientOSDarwin || runtime.GOOS == constant.ArisClientOSLinux
	supportedArch := runtime.GOARCH == constant.ArisClientArchAMD64 || runtime.GOARCH == constant.ArisClientArchARM64
	if !supportedOS || !supportedArch {
		return constant.ClientUpdateNoAsset, ierr.Newf(
			ierr.ErrValidation,
			i18n.T(constant.UpdateMsgUnsupportedPlatform),
			runtime.GOOS,
			runtime.GOARCH,
		)
	}
	return fmt.Sprintf(constant.ArisClientReleaseAssetFormat, runtime.GOOS, runtime.GOARCH), nil
}

// tagFromURL 从 releases/download/<tag>/<asset> 形式的地址中取出版本 tag
func tagFromURL(target *url.URL) string {
	if target == nil {
		return constant.ClientUpdateNoVersion
	}
	segments := strings.Split(target.Path, constant.ClientPathSeparator)
	index := slices.Index(segments, constant.ArisClientReleaseDownloadSegment)
	if index < constant.ClientUpdateFirstPathSegment || index+constant.ClientUpdateTagOffset >= len(segments) {
		return constant.ClientUpdateNoVersion
	}
	return segments[index+constant.ClientUpdateTagOffset]
}

// downloadAsset 下载当前平台的 release 归档
func downloadAsset(ctx context.Context, base string, hc *http.Client, report func(int64, int64)) ([]byte, error) {
	asset, err := assetName()
	if err != nil {
		return nil, err
	}
	return getBody(
		ctx,
		hc,
		base+constant.ClientPathSeparator+asset,
		constant.ArisClientUpdateMaxArchiveBytes,
		report,
	)
}

// verifyChecksum 下载 .sha256 并比对归档摘要
func verifyChecksum(ctx context.Context, base string, hc *http.Client, archive []byte) error {
	asset, err := assetName()
	if err != nil {
		return err
	}
	checksumURL := base + constant.ClientPathSeparator + asset + constant.ArisClientReleaseChecksumSuffix
	data, err := getBody(
		ctx,
		hc,
		checksumURL,
		constant.ArisClientUpdateMaxArchiveBytes,
		nil,
	)
	if err != nil {
		return err
	}
	return checkDigest(asset, archive, data)
}

func checkDigest(asset string, archive, data []byte) error {
	expected, err := parseChecksum(string(data), asset)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if !strings.EqualFold(expected, hex.EncodeToString(sum[:])) {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgInvalidChecksum))
	}
	return nil
}

// parseChecksum 解析 sha256 文件：必须恰好一行有效摘要，摘要是 64 位 hex。
// sha256sum 两列格式的第二列允许带目录（发布产物形如 `build/client/aris-darwin-arm64.tar.gz`），
// 只取 basename 与当前资产名比对；口径与 install_aris_client.sh.tmpl 一致（脚本直接取首列）。
func parseChecksum(content, asset string) (string, error) {
	invalid := func() (string, error) {
		return constant.ClientUpdateNoDigest, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgInvalidChecksumFile))
	}
	var digest string
	for line := range strings.SplitSeq(content, constant.NewlineLF) {
		fields := strings.Fields(line)
		if len(fields) == constant.ClientUpdateEmptyLineFields {
			continue
		}
		if digest != constant.ClientUpdateNoDigest ||
			len(fields) > constant.ClientUpdateFieldsWithFilename ||
			len(fields[constant.ClientUpdateDigestField]) != hex.EncodedLen(sha256.Size) {
			return invalid()
		}
		if len(fields) == constant.ClientUpdateFieldsWithFilename &&
			path.Base(strings.TrimPrefix(fields[constant.ClientUpdateFilenameField], constant.ClientUpdateBinaryFileMarker)) != asset {
			return invalid()
		}
		if _, decodeErr := hex.DecodeString(fields[constant.ClientUpdateDigestField]); decodeErr != nil {
			return invalid()
		}
		digest = fields[constant.ClientUpdateDigestField]
	}
	if digest == constant.ClientUpdateNoDigest {
		return invalid()
	}
	return digest, nil
}

// getBody 发起 GET 并读取响应体，不为校验文件单独展示进度。
func getBody(
	ctx context.Context,
	hc *http.Client,
	target string,
	limit int64,
	report func(int64, int64),
) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, ierr.New(ierr.ErrBadRequest, i18n.T(constant.UpdateMsgCreateDownload))
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, requestFailure(err, i18n.T(constant.UpdateMsgDownloadFailed))
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // best-effort close
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, ierr.Newf(ierr.ErrProxySend, i18n.T(constant.UpdateMsgAssetRejected), resp.StatusCode)
	}
	// 多读 1 字节用于区分「恰好等于上限」与「超过上限被截断」。
	body := io.LimitReader(resp.Body, limit+constant.ClientOverflowProbeBytes)
	total := resp.ContentLength
	showProgress := report != nil && total > constant.ClientNoBytes
	if showProgress {
		report(constant.ClientNoBytes, total)
		body = &progressReader{Reader: body, total: total, report: report}
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, ierr.New(ierr.ErrProxySend, i18n.T(constant.UpdateMsgReadFailed))
	}
	if int64(len(data)) > limit {
		return nil, ierr.Newf(
			ierr.ErrProxySend,
			i18n.T(constant.UpdateMsgArchiveTooLarge),
			limit,
		)
	}
	if showProgress {
		report(int64(len(data)), total)
	}
	return data, nil
}

type progressReader struct {
	io.Reader
	total    int64
	received int64
	report   func(int64, int64)
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.received += int64(n)
	// 读完且确认未超出上限后才报告 100%，避免失败的下载显示完成。
	if n > constant.ClientNoBytes && r.received < r.total {
		r.report(r.received, r.total)
	}
	return n, err
}

// extractBinary 从 tar.gz 归档中取出 aris 二进制
func extractBinary(archive []byte) ([]byte, error) {
	gzipReader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgOpenArchive))
	}
	defer func() { _ = gzipReader.Close() }() //nolint:errcheck // best-effort close

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgReadArchive))
		}
		if header.Name != constant.ArisClientBinaryFileName {
			continue
		}
		// 多读 1 字节：LimitReader 达到上限不会报错，超限必须显式拒绝，
		// 否则压缩比高的归档可以解出超过上限的二进制并被静默截断安装。
		binary, err := io.ReadAll(io.LimitReader(tarReader, constant.ArisClientUpdateMaxArchiveBytes+constant.ClientOverflowProbeBytes))
		if err != nil {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgExtractFailed))
		}
		if int64(len(binary)) > constant.ArisClientUpdateMaxArchiveBytes {
			return nil, ierr.Newf(
				ierr.ErrValidation,
				i18n.T(constant.UpdateMsgBinaryTooLarge),
				constant.ArisClientUpdateMaxArchiveBytes,
			)
		}
		return binary, nil
	}
	return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgMissingBinary))
}

// ensureWritableDir 预检目标目录可写：创建并删除一个临时探针文件，失败即提前返回。
func ensureWritableDir(dir string) error {
	probe, err := os.CreateTemp(dir, constant.ArisClientUpdateProbePattern)
	if err != nil {
		return ierr.Wrap(ierr.ErrInternal, err, i18n.T(constant.UpdateMsgReadOnly))
	}
	name := probe.Name()
	_ = probe.Close()   //nolint:errcheck // probe 只用于探测可写性
	_ = os.Remove(name) //nolint:errcheck // best-effort cleanup
	return nil
}

// resolveBaseURL 解析更新源并校验：显式参数 > ARIS_UPDATE_BASE_URL > 内置默认
func resolveBaseURL(base string) (string, error) {
	if base == constant.ClientUpdateUnsetSource {
		base = strings.TrimSpace(os.Getenv(constant.ArisClientUpdateBaseURLEnv))
	}
	if base == constant.ClientUpdateUnsetSource {
		base = constant.ArisClientReleaseBaseURL
	}
	resolved := strings.TrimRight(base, constant.ClientPathSeparator)
	if err := validateBaseURL(resolved); err != nil {
		return constant.ClientUpdateUnsetSource, err
	}
	return resolved, nil
}

// validateBaseURL 校验更新源：必须 https；http 只允许 loopback（本地镜像与测试），
// 否则等于用明文下发可执行文件。
func validateBaseURL(base string) error {
	parsed, err := url.Parse(base)
	if err != nil {
		return sourceFailure(i18n.T(constant.UpdateMsgParseSource))
	}
	if parsed.Host == constant.ClientUpdateUnsetSource {
		return rejectSource(parsed)
	}
	if parsed.Scheme == constant.ArisClientSchemeHTTPS {
		return nil
	}
	ip := net.ParseIP(parsed.Hostname())
	if parsed.Hostname() == constant.ArisClientLoopbackHost || (ip != nil && ip.IsLoopback()) {
		return nil
	}
	return rejectSource(parsed)
}

// newHTTPClient 构造自更新 HTTP client：限制重定向跳数，且每一跳都必须通过更新源校验，
// 挡掉 https→http 降级与跨源明文跳转（归档与校验文件同源下载，静默跟随重定向会一起被换掉）。
func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= constant.ArisClientUpdateMaxRedirects {
				return sourceFailure(i18n.T(constant.UpdateMsgRedirectLimit))
			}
			return validateBaseURL(req.URL.Scheme + constant.URLSchemeSeparator + req.URL.Host)
		},
	}
}

// 只有本包生成的更新源错误可以穿过 net/http；外部客户端也可能返回 ErrValidation。
type sourceError struct{ error }

func (e *sourceError) Unwrap() error { return e.error }

func sourceFailure(message string) error {
	return &sourceError{error: ierr.New(ierr.ErrValidation, message)}
}

func rejectSource(source *url.URL) error {
	return sourceFailure(fmt.Sprintf(
		i18n.T(constant.UpdateMsgInsecureSource),
		ui.ServerOrigin(source.String()),
	))
}

// net/http 会将完整的重定向 URL 拼进错误；只展示客户端自己的校验原因。
func requestFailure(err error, fallback string) error {
	var local *sourceError
	if errors.As(err, &local) {
		return ierr.Wrap(ierr.ErrProxySend, local, fallback)
	}
	return ierr.New(ierr.ErrProxySend, fallback)
}
