package dao_paginate

import (
	"testing"

	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/common/enum"
	"github.com/hcd233/aris-mass/internal/common/model"
	"github.com/hcd233/aris-mass/internal/infrastructure/database/dao"
	dbmodel "github.com/hcd233/aris-mass/internal/infrastructure/database/model"
)

func TestPaginateWritesBackDefaultsToCommonParamPointer(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	if err := db.AutoMigrate(&dbmodel.User{}); err != nil {
		t.Fatalf("failed to migrate users: %v", err)
	}

	param := &model.CommonParam{}
	_, pageInfo, err := dao.GetUserDAO().Paginate(db, &dbmodel.User{}, constant.UserRepoFieldsFull, param)
	if err != nil {
		t.Fatalf("Paginate failed: %v", err)
	}
	if param.Page != 1 || param.PageSize != 20 {
		t.Fatalf("param page/pageSize not written back: %+v", param)
	}
	if param.Sort != enum.SortAsc || param.SortField != constant.FieldID {
		t.Fatalf("param sort defaults not written back: sort=%q field=%q", param.Sort, param.SortField)
	}
	if pageInfo.Page != 1 || pageInfo.PageSize != 20 || pageInfo.Total != 0 {
		t.Fatalf("pageInfo = %+v, want page=1 size=20 total=0", pageInfo)
	}
}

func TestPaginateKeepsExplicitCommonParamValues(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	if err := db.AutoMigrate(&dbmodel.User{}); err != nil {
		t.Fatalf("failed to migrate users: %v", err)
	}

	param := &model.CommonParam{
		PageParam: model.PageParam{Page: 2, PageSize: 5},
		SortParam: model.SortParam{Sort: enum.SortDesc, SortField: constant.FieldName},
	}
	_, pageInfo, err := dao.GetUserDAO().Paginate(db, &dbmodel.User{}, constant.UserRepoFieldsFull, param)
	if err != nil {
		t.Fatalf("Paginate failed: %v", err)
	}
	if param.Page != 2 || param.PageSize != 5 || param.Sort != enum.SortDesc || param.SortField != constant.FieldName {
		t.Fatalf("explicit param fields mutated: %+v", param)
	}
	if pageInfo.Page != 2 || pageInfo.PageSize != 5 {
		t.Fatalf("pageInfo = %+v, want page=2 size=5", pageInfo)
	}
}
