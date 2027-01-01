package lintconv

import (
	"go/ast"
	"path"
	"strconv"
	"strings"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

func (c *checker) checkTesting() {
	for _, file := range c.files {
		isTestFile := strings.HasSuffix(file.Path, constant.ConvCheckSuffixTestGo)
		if isTestFile {
			c.checkTestLocation(file)
		}
		for _, imp := range file.File.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			switch {
			case isPackageOrSubpackage(importPath, constant.ConvCheckImportTestify):
				c.report(file, imp, enum.SeverityError, constant.RuleTestingTestify, constant.ConvCheckMsgTestingTestify)
			case isPackageOrSubpackage(importPath, constant.ConvCheckImportGoMock),
				isPackageOrSubpackage(importPath, constant.ConvCheckImportUberGoMock):
				c.report(file, imp, enum.SeverityError, constant.RuleTestingGoMock, constant.ConvCheckMsgTestingGoMock)
			}
		}
		if !isTestFile && !isUnder(file.Path, constant.ConvCheckPathTest) {
			continue
		}
		inspectFile(file, func(node ast.Node) {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return
			}
			receiver, method, ok := selectorName(call.Fun)
			if ok && receiver == constant.ConvCheckRecvTime && method == constant.ConvCheckMethodSleep {
				c.report(file, call, enum.SeverityError, constant.RuleTestingSleep, constant.ConvCheckMsgTestingSleep)
			}
		})
	}
}

func (c *checker) checkTestLocation(file SourceFile) {
	dir := path.Dir(file.Path)
	rule := constant.RuleTestingLocation
	switch {
	case isUnder(dir, constant.ConvCheckPathTestUnit), isUnder(dir, constant.ConvCheckPathTestE2E):
		return
	case isUnder(file.Path, constant.ConvCheckPathInternal):
		rule = constant.RuleTestingInternalFile
	case dir == constant.ConvCheckPathTest, dir == constant.ConvCheckPathTestUnit, dir == constant.ConvCheckPathTestE2E:
		rule = constant.RuleTestingRootFile
	}
	c.report(file, file.File, enum.SeverityError, rule, constant.ConvCheckMsgTestingLocation)
}
