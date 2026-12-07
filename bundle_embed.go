//go:build !nobundle

package main

import (
	"embed"

	"print-service/templating"
)

//go:embed template/*.json
var embeddedTemplatesFS embed.FS

//go:embed assets/*
var embeddedAssetsFS embed.FS

// BuildMode indicates the current compile-time template bundle mode
const BuildMode = "Full Bundle (Embedded Templates)"

func initEmbedded() {
	templating.RegisterEmbeddedTemplates(embeddedTemplatesFS, "template")
	templating.RegisterEmbeddedAssets(embeddedAssetsFS)
}