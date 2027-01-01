package api

import (
	"net/url"
	"strconv"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/samber/mo"
)

// queryField 表示一个待编码到 URL query 的键值对。
type queryField struct {
	key   string
	value string
}

// requiredQueryField 生成必定写入的 query 字段，空字符串同样保留键名。
func requiredQueryField(key, value string) mo.Option[queryField] {
	return mo.Some(queryField{key: key, value: value})
}

// optionalTextQueryField 仅在 value 非空时生成 query 字段。
func optionalTextQueryField(key, value string) mo.Option[queryField] {
	return mo.TupleToOption(queryField{key: key, value: value}, value != constant.EmptyString)
}

// requiredIntQueryField 生成必定写入的整数 query 字段，零值同样写入。
func requiredIntQueryField(key string, value int64) mo.Option[queryField] {
	return mo.Some(queryField{key: key, value: strconv.FormatInt(value, constant.DecimalBase)})
}

// optionalIntQueryField 仅在 value 非零时生成整数 query 字段。
func optionalIntQueryField(key string, value int64) mo.Option[queryField] {
	return mo.TupleToOption(queryField{key: key, value: strconv.FormatInt(value, constant.DecimalBase)}, value != constant.ClientAPIUnsetQueryValue)
}

// buildQueryFields 汇总所有存在的 query 字段；空结果返回非 nil 空 Values。
func buildQueryFields(fields ...mo.Option[queryField]) url.Values {
	q := make(url.Values, len(fields))
	for _, field := range fields {
		if f, ok := field.Get(); ok {
			q.Set(f.key, f.value)
		}
	}
	return q
}
