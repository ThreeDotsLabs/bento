package highlight

import "github.com/alecthomas/chroma/v2"

var TextProto = chroma.MustNewLexer(&chroma.Config{Name: "Protocol Buffer Text Format", Aliases: []string{"textproto", "txtpb", "pbtxt"}, Filenames: []string{"*.txtpb", "*.textproto", "*.pbtxt"}}, func() chroma.Rules {
	return chroma.Rules{
		"root": {
			{Pattern: `\s+`, Type: chroma.TextWhitespace},
			{Pattern: `#[^\n]*`, Type: chroma.CommentSingle},
			{Pattern: `"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'`, Type: chroma.LiteralString},
			{Pattern: `[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}(?![\w-])`, Type: chroma.LiteralString},
			{Pattern: `(?:true|false)(?![\w])`, Type: chroma.KeywordConstant},
			{Pattern: `-?(?:0[xX][0-9a-fA-F]+|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)(?![\w])`, Type: chroma.LiteralNumber},
			{Pattern: `[A-Za-z_][\w.]*`, Type: chroma.NameTag},
			{Pattern: `[{}\[\]<>:,;]`, Type: chroma.Punctuation},
			{Pattern: `.`, Type: chroma.Text},
		},
	}
})

func Named(lang string) chroma.Lexer {
	for _, alias := range TextProto.Config().Aliases {
		if lang == alias {
			return TextProto
		}
	}
	return nil
}
