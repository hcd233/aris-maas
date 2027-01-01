package update

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

var skillsVersion = regexp.MustCompile(constant.ClientUpdateSkillsVersionPattern)

// DownloadSkills 下载并校验指定 Release 的 Skill 归档，返回实际版本。
func DownloadSkills(ctx context.Context, requested string) (archive []byte, tag string, err error) {
	base, err := resolveBaseURL(constant.ClientUpdateUnsetSource)
	if err != nil {
		return nil, constant.ClientUpdateNoVersion, err
	}
	hc := &http.Client{Timeout: constant.ArisClientUpdateDownloadTimeout}
	tag = requested
	if requested == constant.ClientUpdateSkillsLatest {
		probeCtx, cancel := context.WithTimeout(ctx, constant.ArisClientUpdateProbeTimeout)
		defer cancel()
		tag, err = latestAsset(probeCtx, hc, base+constant.ClientPathSeparator+constant.ClientUpdateSkillsAsset)
		if err != nil {
			return nil, constant.ClientUpdateNoVersion, err
		}
	}
	if !skillsVersion.MatchString(tag) {
		return nil, constant.ClientUpdateNoVersion, ierr.New(ierr.ErrValidation, i18n.T(constant.UpdateMsgInvalidSkillsVersion))
	}

	// latest 只探测一次，避免发版时归档与摘要分别来自不同版本。
	target := strings.TrimSuffix(base, constant.ClientUpdateLatestDownloadPath) +
		constant.ClientUpdateReleaseDownloadPath + tag + constant.ClientPathSeparator + constant.ClientUpdateSkillsAsset
	hc.CheckRedirect = validateRedirect
	archive, err = getBody(
		ctx,
		hc,
		target,
		constant.ClientUpdateMaxSkillsArchiveBytes,
		nil,
	)
	if err != nil {
		return nil, constant.ClientUpdateNoVersion, err
	}
	digest, err := getBody(
		ctx,
		hc,
		target+constant.ArisClientReleaseChecksumSuffix,
		constant.ClientUpdateMaxSkillsChecksumBytes,
		nil,
	)
	if err != nil {
		return nil, constant.ClientUpdateNoVersion, err
	}
	if err := checkDigest(constant.ClientUpdateSkillsAsset, archive, digest); err != nil {
		return nil, constant.ClientUpdateNoVersion, err
	}
	return archive, tag, nil
}
