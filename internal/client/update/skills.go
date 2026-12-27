package update

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/hcd233/aris-mass/internal/client/i18n"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/ierr"
)

var skillsVersion = regexp.MustCompile(skillsVersionPattern)

// DownloadSkills 下载并校验指定 Release 的 Skill 归档，返回实际版本。
func DownloadSkills(ctx context.Context, requested string) (archive []byte, tag string, err error) {
	base, err := resolveBaseURL(unsetSource)
	if err != nil {
		return nil, noVersion, err
	}
	hc := &http.Client{Timeout: arisClientUpdateDownloadTimeout}
	tag = requested
	if requested == skillsLatest {
		probeCtx, cancel := context.WithTimeout(ctx, arisClientUpdateProbeTimeout)
		defer cancel()
		tag, err = latestAsset(probeCtx, hc, base+pathSeparator+skillsAsset)
		if err != nil {
			return nil, noVersion, err
		}
	}
	if !skillsVersion.MatchString(tag) {
		return nil, noVersion, ierr.New(ierr.ErrValidation, i18n.Text(invalidSkillsVersionEN, invalidSkillsVersionZH))
	}

	// latest 只探测一次，避免发版时归档与摘要分别来自不同版本。
	target := strings.TrimSuffix(base, latestDownloadPath) + releaseDownloadPath + tag + pathSeparator + skillsAsset
	hc.CheckRedirect = validateRedirect
	archive, err = getBody(
		ctx,
		hc,
		target,
		maxSkillsArchiveBytes,
		nil,
	)
	if err != nil {
		return nil, noVersion, err
	}
	digest, err := getBody(
		ctx,
		hc,
		target+constant.ArisClientReleaseChecksumSuffix,
		maxSkillsChecksumBytes,
		nil,
	)
	if err != nil {
		return nil, noVersion, err
	}
	if err := checkDigest(skillsAsset, archive, digest); err != nil {
		return nil, noVersion, err
	}
	return archive, tag, nil
}
