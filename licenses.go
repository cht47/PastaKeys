package main

// Lizenztexte, die mit dem Programm weitergegeben werden: PastaKeys selbst
// (LICENSE) und die Go-Laufzeit/-Standardbibliothek, die in jedes Go-Programm
// einkompiliert ist (THIRD_PARTY_LICENSES.md). Die BSD-Lizenz von Go verlangt,
// dass ihr Hinweis bei der Weitergabe als Programm dabei ist – deshalb stecken
// beide Texte im Programm: Über-Dialog (Linux: Knopf „Lizenz“, Windows: Link
// „Lizenztexte“) und "pastakeys licenses".

import (
	_ "embed"
	"strings"
)

//go:embed LICENSE
var licensePastaKeys string

//go:embed THIRD_PARTY_LICENSES.md
var licenseThirdParty string

// licenseTexts: Kurzfassung, dann die vollständigen Texte.
func licenseTexts() string {
	rule := strings.Repeat("─", 40)
	third := strings.ReplaceAll(licenseThirdParty, "```\n", "") // Markdown-Codeblöcke als Klartext
	return appLicense + "\n\n" + rule + "\n\n" + strings.TrimSpace(licensePastaKeys) + "\n\n" + rule + "\n\n" + strings.TrimSpace(third) + "\n"
}
