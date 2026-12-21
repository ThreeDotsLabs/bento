# simple-icons: the developer tools' marks

The marks bento draws on a shell tab's tile while a developer tool runs
in it (internal/ui/toolmarks_paths.go, `toolMarks`; which command is
which tool: internal/core/shelltool.go, `ShellTool`).

- Source: simple-icons 13.21.0 (https://github.com/simple-icons/simple-icons,
  the npm package `simple-icons@13.21.0`): each path is the `d` of
  `icons/<slug>.svg` (a 24×24 box, non-zero fill), each colour the `hex`
  of `_data/simple-icons.json`, both as they are.
- Licence of the set: CC0 1.0 (`LICENSE.md`). Some icons carry a licence
  of their own, in the table: their attribution is this file. A
  CC-BY-SA mark adapted is shared on its own terms.
- The marks are their owners' trademarks. bento shows each only to name
  its own program, where that program runs, never to suggest that its
  owner endorses bento; the owners' guidelines are linked in the table.
- Colours: the mark in white on its maker's colour, in
  #1c1f24 where white reads under 2.2:1 on it (Deno, Zig), the same
  in both palettes.

To add a tool: its row here, its line in `toolMarks` from the files
above, its programs in `shellTools`; `TestToolMarks_EveryToolHasItsOwnMark`
fails until all three agree. There is no mark for GNU Make: simple-icons'
"Make" is Make.com's.

| Slug | Title | Colour | Ink | Licence | Source | Guidelines |
|---|---|---|---|---|---|---|
| neovim | Neovim | #57A143 | white | CC-BY-SA-3.0 | https://neovim.io |  |
| vim | Vim | #019733 | white | CC0 (the set) | https://commons.wikimedia.org/wiki/File:Vimlogo.svg |  |
| gnuemacs | GNU Emacs | #7F5AB6 | white | GPL-2.0-or-later | https://git.savannah.gnu.org/cgit/emacs.git/tree/etc/images/icons/hicolor/scalable/apps/emacs.svg |  |
| helix | Helix | #281733 | white | CC0 (the set) | https://helix-editor.com |  |
| go | Go | #00ADD8 | white | CC0 (the set) | https://blog.golang.org/go-brand | https://blog.golang.org/go-brand |
| nodedotjs | Node.js | #5FA04E | white | CC0 (the set) | https://nodejs.org/en/about/branding | https://nodejs.org/en/about/branding |
| deno | Deno | #70FFAF | #1c1f24 | MIT | https://github.com/denoland/docs/blob/5dee713844c7447f80acd4093caa9d350d80bf36/static/img/logo.svg |  |
| bun | Bun | #000000 | white | CC0 (the set) | https://bun.sh/press-kit |  |
| python | Python | #3776AB | white | CC0 (the set) | https://www.python.org/community/logos/ | https://www.python.org/community/logos/ |
| ruby | Ruby | #CC342D | white | CC-BY-SA-2.5 | https://www.ruby-lang.org/en/about/logo/ |  |
| rust | Rust | #000000 | white | CC-BY-SA-4.0 | https://www.rust-lang.org | https://www.rust-lang.org/policies/media-guide |
| php | PHP | #777BB4 | white | CC-BY-SA-4.0 | https://php.net/download-logos.php |  |
| elixir | Elixir | #4B275F | white | CC0 (the set) | https://github.com/elixir-lang/elixir-lang.github.com/tree/031746384ee23b9be19298c92a9699c56cc05845/images/logo |  |
| swift | Swift | #F05138 | white | CC0 (the set) | https://developer.apple.com/swift/resources/ | https://developer.apple.com/swift/resources/ |
| kotlin | Kotlin | #7F52FF | white | CC0 (the set) | https://www.jetbrains.com/company/brand/logos/ | https://www.jetbrains.com/company/brand/ |
| dotnet | .NET | #512BD4 | white | CC0 (the set) | https://github.com/dotnet/brand/blob/defe0408e765b48223a434a0d9a94213edc062f8/logo/dotnet-logo.svg |  |
| lua | Lua | #2C2D72 | white | CC0 (the set) | https://www.lua.org/images/ | https://www.lua.org/images/ |
| zig | Zig | #F7A41D | #1c1f24 | CC-BY-SA-4.0 | https://github.com/ziglang/logo/blob/6446ba8e37a0651da720d8869e1ce9264fa0c0b9/zig-mark.svg |  |
| npm | npm | #CB3837 | white | CC0 (the set) | https://www.npmjs.com | https://docs.npmjs.com/policies/logos-and-usage |
| pnpm | pnpm | #F69220 | white | CC0 (the set) | https://pnpm.io/logos |  |
| yarn | Yarn | #2C8EBB | white | CC-BY-4.0 | https://github.com/yarnpkg/assets/blob/76d30ca2aebed5b73ea8131d972218fb860bd32d/yarn-kitten-circle.svg | https://github.com/yarnpkg/assets/tree/76d30ca2aebed5b73ea8131d972218fb860bd32d |
| gradle | Gradle | #02303A | white | CC0 (the set) | https://gradle.com/brand | https://gradle.com/brand |
| cmake | CMake | #064F8C | white | CC0 (the set) | https://www.kitware.com/platforms/ |  |
| docker | Docker | #2496ED | white | CC0 (the set) | https://www.docker.com/company/newsroom/media-resources |  |
| kubernetes | Kubernetes | #326CE5 | white | CC0 (the set) | https://github.com/kubernetes/kubernetes/tree/cac53883f4714452f3084a22e4be20d042a9df33/logo |  |
| terraform | Terraform | #844FBA | white | CC0 (the set) | https://www.hashicorp.com/brand | https://www.hashicorp.com/brand |
| googlecloud | Google Cloud | #4285F4 | white | CC0 (the set) | https://cloud.google.com |  |
| ansible | Ansible | #EE0000 | white | CC0 (the set) | https://www.ansible.com/logos |  |
| git | Git | #F05032 | white | CC-BY-3.0 | https://git-scm.com/downloads/logos |  |
| github | GitHub | #181717 | white | CC0 (the set) | https://github.com/logos | https://github.com/logos |
| postgresql | PostgreSQL | #4169E1 | white | CC0 (the set) | https://wiki.postgresql.org/wiki/Logo | https://www.postgresql.org/about/policies/trademarks/ |
| mysql | MySQL | #4479A1 | white | CC0 (the set) | https://www.mysql.com/about/legal/logos.html | https://www.mysql.com/about/legal/logos.html |
| redis | Redis | #FF4438 | white | CC0 (the set) | https://redis.io/brand-guidelines | https://redis.io/brand-guidelines |
| sqlite | SQLite | #003B57 | white | CC0 (the set) | https://github.com/sqlite/sqlite/blob/43e862723ec680542ca6f608f9963c0993dd7324/art/sqlite370.eps |  |
