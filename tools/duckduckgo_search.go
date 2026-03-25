package tools

import (
	"context"
	"log"

	"github.com/cloudwego/eino-ext/components/tool/duckduckgo/v2"
	"github.com/cloudwego/eino/components/tool"
)

func DuckduckgoSearchTool() tool.InvokableTool {
	tool, err := duckduckgo.NewTextSearchTool(context.Background(), &duckduckgo.Config{
		ToolName:   "DuckduckgoSearchTool",
		ToolDesc:   "使用 Duckduckgo 在互联网上搜索信息",
		Region:     duckduckgo.RegionWT, // The geographical region for results.
		MaxResults: 10,                  // Limit the number of results returned.
	})
	if err != nil {
		log.Fatal(err)
	}

	return tool
}
