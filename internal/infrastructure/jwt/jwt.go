// Package jwt JWT
package jwt

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// Claims 鉴权结构体
type Claims struct {
	jwt.RegisteredClaims

	UserID uint `json:"user_id"`
}

// TokenSigner JWT token 生成器
type TokenSigner interface {
	EncodeToken(userID uint) (token string, err error)
	DecodeToken(tokenString string) (userID uint, err error)
}

// AccessTokenDecoder 从一次验签返回身份与到期时间。包装器实现该接口时也须执行自身的全部鉴权检查。
type AccessTokenDecoder interface {
	DecodeAccessToken(tokenString string) (userID uint, expiresAt time.Time, err error)
}

type tokenSigner struct {
	JwtTokenSecret  string
	JwtTokenExpired time.Duration
}

// EncodeToken 生成JWT token
func (s *tokenSigner) EncodeToken(userID uint) (token string, err error) {
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(s.JwtTokenExpired)),
			Issuer:    constant.ProjectName,
			Audience:  jwt.ClaimStrings{constant.ProjectName},
		},
	}

	token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.JwtTokenSecret))
	return
}

// DecodeToken 解析JWT token
func (s *tokenSigner) DecodeToken(tokenString string) (uint, error) {
	id, _, err := s.DecodeAccessToken(tokenString)
	return id, err
}

// DecodeAccessToken 从同一次签名校验得到身份和过期时间。仅返回身份的签名器不能开启长连接。
func DecodeAccessToken(signer TokenSigner, tokenString string) (userID uint, expiresAt time.Time, err error) {
	if s, ok := signer.(AccessTokenDecoder); ok {
		return s.DecodeAccessToken(tokenString)
	}
	userID, err = signer.DecodeToken(tokenString)
	return
}

func (s *tokenSigner) parseToken(tokenString, project string) (*jwt.Token, error) {
	return jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ierr.New(ierr.ErrJWTDecode, "unexpected signing method")
		}
		return []byte(s.JwtTokenSecret), nil
	}, jwt.WithIssuer(project), jwt.WithAudience(project), jwt.WithExpirationRequired())
}

func (s *tokenSigner) DecodeAccessToken(tokenString string) (userID uint, expiresAt time.Time, err error) {
	token, err := s.parseToken(tokenString, constant.ProjectName)
	// 旧会话自然过期前仍可刷新，签发者与受众必须成对匹配，不能混用。
	if errors.Is(err, jwt.ErrTokenInvalidIssuer) {
		token, err = s.parseToken(tokenString, constant.LegacyProjectName)
	}
	if err != nil {
		return
	}

	claims, ok := token.Claims.(*Claims)

	if !ok || !token.Valid {
		err = ierr.New(ierr.ErrJWTDecode, "token is invalid")
		return
	}

	expiresAt = claims.ExpiresAt.Time
	userID = claims.UserID
	return
}
