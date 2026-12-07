//go:build nobundle

package main

import (
	"embed"

	"print-service/templating"
)

//go:embed assets/*
var embeddedAssetsFS embed.FS

// BuildMode indicates the current compile-time template bundle mode
const BuildMode = "Pisah / External Templates (No-Bundle)"

func initEmbedded() {
	templating.RegisterEmbeddedTemplates(nil, "")
	templating.RegisterEmbeddedAssets(embeddedAssetsFS)
}