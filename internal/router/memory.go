package router

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/hcd233/aris-mass/internal/common/constant"
	"github.com/hcd233/aris-mass/internal/handler"
)

func memoryOperation(id, method, path string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: path, Summary: id, Tags: []string{constant.TagClient}, Security: []map[string][]string{{constant.SecuritySchemeAPIKey: {}}}, RejectUnknownQueryParameters: true, MaxBodyBytes: 64 << 10}
}

func initMemoryCLIRouter(api huma.API, h handler.MemoryHandler) {
	huma.Register(api, memoryOperation("memoryIdentity", http.MethodGet, constant.MemoryIdentityRoutePath), h.HandleMemoryIdentity)
	huma.Register(api, memoryOperation("memoryCreation", http.MethodGet, constant.MemoryCreationRoutePath), h.HandleMemoryCreation)
	huma.Register(api, memoryOperation("memoryCreateProject", http.MethodPost, constant.MemoryCreateProjectRoutePath), h.HandleMemoryCreateProject)
	huma.Register(api, memoryOperation("memoryListProjects", http.MethodGet, constant.MemoryListProjectsRoutePath), h.HandleMemoryListProjects)
	huma.Register(api, memoryOperation("memoryGetProject", http.MethodGet, constant.MemoryCreateProjectRoutePath), h.HandleMemoryGetProject)
	huma.Register(api, memoryOperation("memoryUpdateProject", http.MethodPatch, constant.MemoryCreateProjectRoutePath), h.HandleMemoryUpdateProject)
	huma.Register(api, memoryOperation("memoryDeleteProject", http.MethodDelete, constant.MemoryCreateProjectRoutePath), h.HandleMemoryDeleteProject)
	huma.Register(api, memoryOperation("memoryGetPreference", http.MethodGet, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryGetPreference)
	huma.Register(api, memoryOperation("memoryPutPreference", http.MethodPut, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryPutPreference)
	huma.Register(api, memoryOperation("memoryClearPreference", http.MethodDelete, constant.MemoryGetPreferenceRoutePath), h.HandleMemoryClearPreference)
	huma.Register(api, memoryOperation("memoryQuota", http.MethodGet, constant.MemoryQuotaRoutePath), h.HandleMemoryQuota)
	huma.Register(api, memoryOperation("memoryList", http.MethodGet, constant.MemoryListRoutePath), h.HandleMemoryList)
	huma.Register(api, memoryOperation("memoryGet", http.MethodGet, constant.MemoryGetRoutePath), h.HandleMemoryGet)
	huma.Register(api, memoryOperation("memoryPublish", http.MethodPost, constant.MemoryGetRoutePath), h.HandleMemoryPublish)
	huma.Register(api, memoryOperation("memoryUpdate", http.MethodPatch, constant.MemoryGetRoutePath), h.HandleMemoryUpdate)
	huma.Register(api, memoryOperation("memoryDelete", http.MethodDelete, constant.MemoryGetRoutePath), h.HandleMemoryDelete)
}
