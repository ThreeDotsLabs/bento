package main

type source struct {
	name, about string
	files       []string
}

var sources = []source{
	{
		name: "libghostty-vt",
		about: "Ghostty's terminal library, linked statically (third_party/libghostty),\n" +
			"with the code it bundles. MIT; what it bundles under MIT, Apache-2.0,\n" +
			"BSD-3-Clause and the Unicode License v3, as NOTICE lists.",
		files: []string{"third_party/libghostty/NOTICE", "third_party/libghostty/LICENSES/*"},
	},
	{
		name:  "Inter",
		about: "The interface's font. SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-Inter.txt"},
	},
	{
		name:  "IBM Plex Sans",
		about: "SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-IBMPlexSans.txt"},
	},
	{
		name:  "IBM Plex Mono",
		about: "SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-IBMPlexMono.txt"},
	},
	{
		name:  "JetBrains Mono",
		about: "SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-JetBrainsMono.txt"},
	},
	{
		name:  "Literata",
		about: "SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-Literata.txt"},
	},
	{
		name:  "Source Code Pro",
		about: "The terminal's and the editor's default font. SIL Open Font License 1.1.",
		files: []string{"internal/ui/theme/fonts/OFL-SourceCodePro.txt"},
	},
	{
		name:  "Seti UI icons",
		about: "The file icons of the trees (Seti.ttf, seti.woff and its mapping). MIT.",
		files: []string{"internal/fileicons/seti/LICENSE.txt"},
	},
	{
		name: "Mermaid",
		about: "Draws diagrams in Markdown, with the npm packages its bundle holds;\n" +
			"each package's licence below.",
		files: []string{"internal/mermaid/assets/LICENSES.txt"},
	},
	{
		name:  "gitleaks' rules",
		about: "The rules bento finds secrets by (gitleaks.toml, gitleaks v8.30.1). MIT.",
		files: []string{"internal/secrets/gitleaks/LICENSE"},
	},
	{
		name:  "Notification sounds",
		about: "Mixed from the Versilian Community Sample Library. CC0 1.0.",
		files: []string{"internal/notify/sounds/NOTICE"},
	},
	{
		name: "Emoji One: top hat",
		about: "\"Top hat\" (U+1F3A9) by Emoji One, from Emoji One 2.2.7,\n" +
			"https://github.com/EmojiTwo/emojitwo, licensed under CC BY 4.0,\n" +
			"https://creativecommons.org/licenses/by/4.0/. Changed: scaled, tipped\n" +
			"12° to the left and set over a moustache, as the Concierge's mark.",
		files: []string{"third_party/emojione/LICENSE"},
	},
	{
		name:  "file-icons: Moustache",
		about: "The moustache of the Concierge's mark (https://github.com/file-icons/icons). ISC.",
		files: []string{"third_party/file-icons/LICENSE.md"},
	},
	{
		name:  "Phosphor Icons",
		about: "The interface's icons and the spaces' tiles (@phosphor-icons/core 2.1.1). MIT.",
		files: []string{"third_party/phosphor/LICENSE"},
	},
	{
		name: "OpenCode's logo",
		about: "Drawn where an agent runs OpenCode, to name it. MIT. OpenCode and the\n" +
			"OpenCode logo are trademarks of Anomaly, who don't endorse bento.",
		files: []string{"third_party/opencode/LICENSE"},
	},
	{
		name: "Simple Icons: the developer tools' marks",
		about: "The marks on a shell tab's tile while a developer tool runs in it\n" +
			"(simple-icons 13.21.0, https://github.com/simple-icons/simple-icons).\n" +
			"The set is CC0 1.0; the icons with a licence of their own, and their\n" +
			"attribution, are in the table that follows. The marks are their\n" +
			"owners' trademarks; no owner endorses bento.",
		files: []string{"third_party/simple-icons/LICENSE.md", "third_party/simple-icons/README.md"},
	},
	{
		name:  "GitHub Linguist",
		about: "An excerpt of its list of languages (languages.yml, v9.7.0). MIT.",
		files: []string{"third_party/linguist/LICENSE"},
	},
}
