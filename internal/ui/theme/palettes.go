// Color tokens of each palette, in light and dark variants. The Doop canvas
// lntZGY5WHB holds the same values.

package theme

// Colors holds one variant, light or dark, of a palette's color tokens.
type Colors struct {
	Bed          string
	BedHover     string
	Paper        string
	Surface      string
	SurfaceHover string
	Code         string
	Ink          string
	InkMuted     string
	InkFaint     string
	Line         string
	LineSoft     string
	Accent       string
	AccentHover  string
	AccentSoft   string
	AccentInk    string
	Selection    string
	Danger       string
	DangerSoft   string
	Warning      string
	WarningSoft  string
	Success      string
	SuccessSoft  string
	SynKeyword   string
	SynString    string
	SynNumber    string
	SynComment   string
	SynFunction  string
	SynType      string
	SynProperty  string
}

var base = [2]Colors{
	Colors{Bed: "#e8ebe9", BedHover: "#dde1df", Paper: "#fcfdfc", Surface: "#fff", SurfaceHover: "#f0f3f1", Code: "#f2f5f3", Ink: "#171a1b", InkMuted: "#5b6563", InkFaint: "#858f8c", Line: "#d3d8d5", LineSoft: "#e3e7e5", Accent: "#1f5fc4", AccentHover: "#194fa6", AccentSoft: "#e2ebf9", AccentInk: "#fff", Selection: "#1f5fc426", Danger: "#b3362e", DangerSoft: "#fae8e6", Warning: "#8f5b00", WarningSoft: "#faf0d9", Success: "#1f7348", SuccessSoft: "#dff1e6", SynKeyword: "#9a2f6c", SynString: "#1e7a4c", SynNumber: "#b25400", SynComment: "#66706c", SynFunction: "#1f5fc4", SynType: "#0e7490", SynProperty: "#2e4a8c"},
	Colors{Bed: "#0f1212", BedHover: "#1a1e1e", Paper: "#151919", Surface: "#1c2121", SurfaceHover: "#262c2c", Code: "#1a1f1f", Ink: "#e7ebe9", InkMuted: "#9ca6a3", InkFaint: "#6a7471", Line: "#2a3030", LineSoft: "#212727", Accent: "#7caef7", AccentHover: "#9bc1fa", AccentSoft: "#1a2a45", AccentInk: "#08111f", Selection: "#7caef733", Danger: "#f28c84", DangerSoft: "#3a1f1d", Warning: "#e8b65c", WarningSoft: "#30250f", Success: "#6fcb9c", SuccessSoft: "#163025", SynKeyword: "#e08dbf", SynString: "#7fcb9e", SynNumber: "#eba25e", SynComment: "#7a8582", SynFunction: "#7caef7", SynType: "#62c6dc", SynProperty: "#a9bff0"},
}

// overrides holds the tokens each palette sets over the base palette.
var overrides = map[string][2]Colors{
	"warm": {
		Colors{Bed: "#ede7dc", BedHover: "#e3dbc9", Paper: "#fbf8f1", Surface: "#fffdf8", SurfaceHover: "#f3ede0", Code: "#f2ece0", Ink: "#261f18", InkMuted: "#695e52", InkFaint: "#968a7d", Line: "#dbd2c3", LineSoft: "#eae2d4", Accent: "#a6551e", AccentHover: "#8c4516", AccentSoft: "#f6e7da", AccentInk: "#fff", Selection: "#a6551e26"},
		Colors{Bed: "#14110e", BedHover: "#1f1a15", Paper: "#1a1612", Surface: "#231e19", SurfaceHover: "#2d2721", Code: "#221d18", Ink: "#ede5da", InkMuted: "#a89d8f", InkFaint: "#786f64", Line: "#352e27", LineSoft: "#2a241e", Accent: "#e0a067", AccentHover: "#ebb787", AccentSoft: "#362619", AccentInk: "#1c1208", Selection: "#e0a06733"},
	},
	"sage": {
		Colors{Bed: "#e4ece6", BedHover: "#d8e3db", Paper: "#f6faf7", Surface: "#fcfffd", SurfaceHover: "#ebf3ed", Code: "#ecf4ee", Ink: "#152019", InkMuted: "#516357", InkFaint: "#7f9185", Line: "#cdd9d0", LineSoft: "#dfe9e2", Accent: "#1c7046", AccentHover: "#165c39", AccentSoft: "#ddf1e6", AccentInk: "#fff", Selection: "#1c704626"},
		Colors{Bed: "#0e1411", BedHover: "#17211c", Paper: "#131b17", Surface: "#1a241f", SurfaceHover: "#233029", Code: "#18221d", Ink: "#e4eee7", InkMuted: "#94a89b", InkFaint: "#65786c", Line: "#27362e", LineSoft: "#1f2c25", Accent: "#6fcb9c", AccentHover: "#90dab4", AccentSoft: "#163024", AccentInk: "#07170f", Selection: "#6fcb9c33"},
	},
	"slate": {
		Colors{Bed: "#e6eaf1", BedHover: "#dbe0ea", Paper: "#f8faff", Surface: "#ffffff", SurfaceHover: "#edf1f8", Code: "#eef2f8", Ink: "#151923", InkMuted: "#566073", InkFaint: "#838ea3", Line: "#cfd6e4", LineSoft: "#e1e6f0", Accent: "#3754c9", AccentHover: "#2d46ad", AccentSoft: "#e4e9fb", AccentInk: "#fff", Selection: "#3754c926"},
		Colors{Bed: "#0e1118", BedHover: "#171c27", Paper: "#131720", Surface: "#1b212e", SurfaceHover: "#252d3d", Code: "#191f2b", Ink: "#e6ebf5", InkMuted: "#97a2b8", InkFaint: "#677287", Line: "#293245", LineSoft: "#202736", Accent: "#8ca4ff", AccentHover: "#abc0ff", AccentSoft: "#1d284a", AccentInk: "#091024", Selection: "#8ca4ff33"},
	},
	"contrast": {
		Colors{Bed: "#e5e5e5", BedHover: "#d6d6d6", Paper: "#ffffff", Surface: "#ffffff", SurfaceHover: "#efefef", Code: "#f2f2f2", Ink: "#000000", InkMuted: "#333333", InkFaint: "#595959", Line: "#999999", LineSoft: "#cccccc", Accent: "#0044bb", AccentHover: "#003399", AccentSoft: "#dde8ff", AccentInk: "#fff", Selection: "#0044bb2b"},
		Colors{Bed: "#000000", BedHover: "#171717", Paper: "#0a0a0a", Surface: "#141414", SurfaceHover: "#242424", Code: "#141414", Ink: "#ffffff", InkMuted: "#cccccc", InkFaint: "#999999", Line: "#4d4d4d", LineSoft: "#303030", Accent: "#82b8ff", AccentHover: "#a8ceff", AccentSoft: "#142a4f", AccentInk: "#000000", Selection: "#82b8ff40"},
	},
	"solarized": {
		Colors{Bed: "#eee8d5", BedHover: "#e0ddcc", Paper: "#fdf6e3", Surface: "#fffbef", SurfaceHover: "#eeede3", Code: "#f5efdc", Ink: "#073642", InkMuted: "#586e75", InkFaint: "#93a1a1", Line: "#e0dac6", LineSoft: "#eee8d4", Accent: "#1f6fab", AccentHover: "#1a5e91", AccentSoft: "#e2e6dc", AccentInk: "#ffffff", Selection: "#1f6fab26", SynKeyword: "#859900", SynString: "#2aa198", SynNumber: "#d33682", SynComment: "#93a1a1", SynFunction: "#268bd2", SynType: "#b58900", SynProperty: "#cb4b16"},
		Colors{Bed: "#00212b", BedHover: "#0e2d35", Paper: "#002b36", Surface: "#073642", SurfaceHover: "#17424c", Code: "#01313d", Ink: "#eee8d5", InkMuted: "#93a1a1", InkFaint: "#657b83", Line: "#0d4352", LineSoft: "#063744", Accent: "#3d9be0", AccentHover: "#64afe6", AccentSoft: "#0b3f55", AccentInk: "#002b36", Selection: "#3d9be033", SynKeyword: "#859900", SynString: "#2aa198", SynNumber: "#d33682", SynComment: "#6c8790", SynFunction: "#268bd2", SynType: "#b58900", SynProperty: "#cb4b16"},
	},
	"gruvbox": {
		Colors{Bed: "#ebdbb2", BedHover: "#e0d1ab", Paper: "#fbf1c7", Surface: "#f9f5d7", SurfaceHover: "#ece8cc", Code: "#f2e5bc", Ink: "#3c3836", InkMuted: "#665c54", InkFaint: "#928374", Line: "#d5c4a1", LineSoft: "#e8dab4", Accent: "#076678", AccentHover: "#065766", AccentSoft: "#dee0be", AccentInk: "#ffffff", Selection: "#07667826", SynKeyword: "#9d0006", SynString: "#79740e", SynNumber: "#8f3f71", SynComment: "#928374", SynFunction: "#427b58", SynType: "#b57614", SynProperty: "#076678"},
		Colors{Bed: "#1d2021", BedHover: "#292b2a", Paper: "#282828", Surface: "#32302f", SurfaceHover: "#3f3c38", Code: "#32302f", Ink: "#ebdbb2", InkMuted: "#bdae93", InkFaint: "#7c6f64", Line: "#3c3836", LineSoft: "#32302f", Accent: "#83a598", AccentHover: "#9cb7ad", AccentSoft: "#383e3c", AccentInk: "#1d2021", Selection: "#83a59833", SynKeyword: "#fb4934", SynString: "#b8bb26", SynNumber: "#d3869b", SynComment: "#928374", SynFunction: "#8ec07c", SynType: "#fabd2f", SynProperty: "#83a598"},
	},
	"nord": {
		Colors{Bed: "#e5e9f0", BedHover: "#dadee5", Paper: "#eceff4", Surface: "#f5f7fa", SurfaceHover: "#e7e9ed", Code: "#e5e9f0", Ink: "#2e3440", InkMuted: "#4c566a", InkFaint: "#7b88a1", Line: "#d8dee9", LineSoft: "#e2e6ee", Accent: "#5e81ac", AccentHover: "#506e92", AccentSoft: "#dbe2eb", AccentInk: "#ffffff", Selection: "#5e81ac26", SynKeyword: "#5e81ac", SynString: "#5d8a3c", SynNumber: "#9c5d8e", SynComment: "#7b88a1", SynFunction: "#2b7a87", SynType: "#8a6d2a", SynProperty: "#a6553f"},
		Colors{Bed: "#242933", BedHover: "#30353f", Paper: "#2e3440", Surface: "#3b4252", SurfaceHover: "#474e5d", Code: "#343a47", Ink: "#eceff4", InkMuted: "#a5adbb", InkFaint: "#6f7a8e", Line: "#434c5e", LineSoft: "#38404f", Accent: "#88c0d0", AccentHover: "#a0cdd9", AccentSoft: "#3e4d5a", AccentInk: "#2e3440", Selection: "#88c0d033", SynKeyword: "#81a1c1", SynString: "#a3be8c", SynNumber: "#b48ead", SynComment: "#7b88a1", SynFunction: "#88c0d0", SynType: "#ebcb8b", SynProperty: "#d08770"},
	},
	"dracula": {
		Colors{Bed: "#efe9d0", BedHover: "#e3ddc5", Paper: "#fffbeb", Surface: "#fffdf5", SurfaceHover: "#efede6", Code: "#f5f0dc", Ink: "#1f1f1f", InkMuted: "#635d4a", InkFaint: "#8e8873", Line: "#ded8c0", LineSoft: "#eeead6", Accent: "#644ac9", AccentHover: "#553fab", AccentSoft: "#ece6e7", AccentInk: "#ffffff", Selection: "#644ac926", SynKeyword: "#a3144d", SynString: "#846e15", SynNumber: "#644ac9", SynComment: "#6c664b", SynFunction: "#14710a", SynType: "#036a96", SynProperty: "#a34d14"},
		Colors{Bed: "#21222c", BedHover: "#2e2f38", Paper: "#282a36", Surface: "#343746", SurfaceHover: "#424552", Code: "#2f3140", Ink: "#f8f8f2", InkMuted: "#b6b9cc", InkFaint: "#6272a4", Line: "#44475a", LineSoft: "#363848", Accent: "#bd93f9", AccentHover: "#caa9fa", AccentSoft: "#433d59", AccentInk: "#21222c", Selection: "#bd93f933", SynKeyword: "#ff79c6", SynString: "#f1fa8c", SynNumber: "#bd93f9", SynComment: "#6272a4", SynFunction: "#50fa7b", SynType: "#8be9fd", SynProperty: "#ffb86c"},
	},
	"catppuccin": {
		Colors{Bed: "#e6e9ef", BedHover: "#dde0e7", Paper: "#eff1f5", Surface: "#f5f6f9", SurfaceHover: "#e9eaef", Code: "#e6e9ef", Ink: "#4c4f69", InkMuted: "#6c6f85", InkFaint: "#8c8fa1", Line: "#ccd0da", LineSoft: "#dee0e8", Accent: "#8839ef", AccentHover: "#7430cb", AccentSoft: "#e3dbf4", AccentInk: "#ffffff", Selection: "#8839ef26", SynKeyword: "#8839ef", SynString: "#40a02b", SynNumber: "#fe640b", SynComment: "#8c8fa1", SynFunction: "#1e66f5", SynType: "#df8e1d", SynProperty: "#179299"},
		Colors{Bed: "#181825", BedHover: "#232331", Paper: "#1e1e2e", Surface: "#313244", SurfaceHover: "#3c3d50", Code: "#252536", Ink: "#cdd6f4", InkMuted: "#a6adc8", InkFaint: "#7f849c", Line: "#383a4e", LineSoft: "#2b2c3e", Accent: "#cba6f7", AccentHover: "#d5b8f9", AccentSoft: "#3d3652", AccentInk: "#1e1e2e", Selection: "#cba6f733", SynKeyword: "#cba6f7", SynString: "#a6e3a1", SynNumber: "#fab387", SynComment: "#7f849c", SynFunction: "#89b4fa", SynType: "#f9e2af", SynProperty: "#94e2d5"},
	},
	"rose-pine": {
		Colors{Bed: "#f2e9e1", BedHover: "#e9e0db", Paper: "#faf4ed", Surface: "#fffaf3", SurfaceHover: "#f3eeea", Code: "#f4ede8", Ink: "#575279", InkMuted: "#797593", InkFaint: "#9893a5", Line: "#dfdad9", LineSoft: "#ece7e3", Accent: "#286983", AccentHover: "#22596f", AccentSoft: "#e1e3e0", AccentInk: "#ffffff", Selection: "#28698326", SynKeyword: "#286983", SynString: "#ea9d34", SynNumber: "#b4637a", SynComment: "#9893a5", SynFunction: "#d7827e", SynType: "#56949f", SynProperty: "#907aa9"},
		Colors{Bed: "#121019", BedHover: "#1e1c26", Paper: "#191724", Surface: "#1f1d2e", SurfaceHover: "#2d2b3c", Code: "#1f1d2e", Ink: "#e0def4", InkMuted: "#908caa", InkFaint: "#6e6a86", Line: "#26233a", LineSoft: "#201d2f", Accent: "#c4a7e7", AccentHover: "#d0b9ec", AccentSoft: "#383147", AccentInk: "#191724", Selection: "#c4a7e733", SynKeyword: "#3e8fb0", SynString: "#f6c177", SynNumber: "#eb6f92", SynComment: "#6e6a86", SynFunction: "#ebbcba", SynType: "#9ccfd8", SynProperty: "#c4a7e7"},
	},
	"tokyo-night": {
		Colors{Bed: "#d0d5e3", BedHover: "#c6cbda", Paper: "#e1e2e7", Surface: "#e9e9ed", SurfaceHover: "#dcdce2", Code: "#d8dae3", Ink: "#2f3651", InkMuted: "#6172b0", InkFaint: "#8990b3", Line: "#c4c8da", LineSoft: "#d2d5e0", Accent: "#2e7de9", AccentHover: "#276ac6", AccentSoft: "#ccd6e7", AccentInk: "#ffffff", Selection: "#2e7de926", SynKeyword: "#9854f1", SynString: "#587539", SynNumber: "#b15c00", SynComment: "#848cb5", SynFunction: "#2e7de9", SynType: "#007197", SynProperty: "#8c6c3e"},
		Colors{Bed: "#16161e", BedHover: "#20212b", Paper: "#1a1b26", Surface: "#24283b", SurfaceHover: "#2f3348", Code: "#1f2335", Ink: "#c0caf5", InkMuted: "#a9b1d6", InkFaint: "#565f89", Line: "#292e42", LineSoft: "#222434", Accent: "#7aa2f7", AccentHover: "#95b5f9", AccentSoft: "#2b334c", AccentInk: "#1a1b26", Selection: "#7aa2f733", SynKeyword: "#bb9af7", SynString: "#9ece6a", SynNumber: "#ff9e64", SynComment: "#565f89", SynFunction: "#7aa2f7", SynType: "#2ac3de", SynProperty: "#73daca"},
	},
	"one": {
		Colors{Bed: "#eaeaeb", BedHover: "#dfdfe1", Paper: "#fafafa", Surface: "#ffffff", SurfaceHover: "#f1f1f2", Code: "#f0f0f1", Ink: "#383a42", InkMuted: "#696c77", InkFaint: "#a0a1a7", Line: "#dbdbdc", LineSoft: "#eaeaeb", Accent: "#4078f2", AccentHover: "#3666ce", AccentSoft: "#e4eaf9", AccentInk: "#ffffff", Selection: "#4078f226", SynKeyword: "#a626a4", SynString: "#50a14f", SynNumber: "#986801", SynComment: "#a0a1a7", SynFunction: "#4078f2", SynType: "#c18401", SynProperty: "#e45649"},
		Colors{Bed: "#21252b", BedHover: "#2c3036", Paper: "#282c34", Surface: "#2c313a", SurfaceHover: "#383d46", Code: "#2c313a", Ink: "#d7dae0", InkMuted: "#abb2bf", InkFaint: "#5c6370", Line: "#3e4451", LineSoft: "#333842", Accent: "#61afef", AccentHover: "#81bff2", AccentSoft: "#324456", AccentInk: "#21252b", Selection: "#61afef33", SynKeyword: "#c678dd", SynString: "#98c379", SynNumber: "#d19a66", SynComment: "#7f848e", SynFunction: "#61afef", SynType: "#e5c07b", SynProperty: "#e06c75"},
	},
	"github": {
		Colors{Bed: "#f6f8fa", BedHover: "#e9ebed", Paper: "#ffffff", Surface: "#ffffff", SurfaceHover: "#eff0f0", Code: "#f6f8fa", Ink: "#1f2328", InkMuted: "#59636e", InkFaint: "#818b98", Line: "#d1d9e0", LineSoft: "#e8ecf0", Accent: "#0969da", AccentHover: "#0859b9", AccentSoft: "#e1edfb", AccentInk: "#ffffff", Selection: "#0969da26", SynKeyword: "#cf222e", SynString: "#0a3069", SynNumber: "#0550ae", SynComment: "#59636e", SynFunction: "#8250df", SynType: "#953800", SynProperty: "#0550ae"},
		Colors{Bed: "#010409", BedHover: "#0f1318", Paper: "#0d1117", Surface: "#151b23", SurfaceHover: "#242a32", Code: "#151b23", Ink: "#f0f6fc", InkMuted: "#9198a1", InkFaint: "#656c76", Line: "#3d444d", LineSoft: "#252a32", Accent: "#4493f8", AccentHover: "#69a9f9", AccentSoft: "#172840", AccentInk: "#0d1117", Selection: "#4493f833", SynKeyword: "#ff7b72", SynString: "#a5d6ff", SynNumber: "#79c0ff", SynComment: "#9198a1", SynFunction: "#d2a8ff", SynType: "#ffa657", SynProperty: "#79c0ff"},
	},
	"everforest": {
		Colors{Bed: "#efebd4", BedHover: "#e4e1cc", Paper: "#fdf6e3", Surface: "#fffbef", SurfaceHover: "#f2efe4", Code: "#f4f0d9", Ink: "#3f4b52", InkMuted: "#708089", InkFaint: "#939f91", Line: "#e0dcc7", LineSoft: "#eee9d5", Accent: "#2f7ea8", AccentHover: "#286b8f", AccentSoft: "#e4e8dc", AccentInk: "#ffffff", Selection: "#2f7ea826", SynKeyword: "#f85552", SynString: "#8da101", SynNumber: "#df69ba", SynComment: "#939f91", SynFunction: "#35a77c", SynType: "#dfa000", SynProperty: "#3a94c5"},
		Colors{Bed: "#232a2e", BedHover: "#2e3335", Paper: "#2d353b", Surface: "#343f44", SurfaceHover: "#3f484b", Code: "#343f44", Ink: "#d3c6aa", InkMuted: "#9da9a0", InkFaint: "#7a8478", Line: "#475258", LineSoft: "#3a444a", Accent: "#a7c080", AccentHover: "#b9cd99", AccentSoft: "#434e47", AccentInk: "#232a2e", Selection: "#a7c08033", SynKeyword: "#e67e80", SynString: "#a7c080", SynNumber: "#d699b6", SynComment: "#859289", SynFunction: "#83c092", SynType: "#dbbc7f", SynProperty: "#7fbbb3"},
	},
	"ayu": {
		Colors{Bed: "#f3f4f5", BedHover: "#e8e9eb", Paper: "#fcfcfc", Surface: "#ffffff", SurfaceHover: "#f1f2f3", Code: "#f3f4f5", Ink: "#3d424d", InkMuted: "#787b80", InkFaint: "#8a9199", Line: "#e6e7e9", LineSoft: "#f1f2f2", Accent: "#c46d14", AccentHover: "#a75d11", AccentSoft: "#f5ebe0", AccentInk: "#ffffff", Selection: "#c46d1426", SynKeyword: "#e27b2c", SynString: "#6f9a00", SynNumber: "#9b6fc8", SynComment: "#8a9199", SynFunction: "#d9952e", SynType: "#2e8fd8", SynProperty: "#3a9fbf"},
		Colors{Bed: "#1c212b", BedHover: "#272b34", Paper: "#1f2430", Surface: "#242936", SurfaceHover: "#303440", Code: "#242936", Ink: "#cccac2", InkMuted: "#a6a49c", InkFaint: "#707a8c", Line: "#343a49", LineSoft: "#2a2f3c", Accent: "#ffcc66", AccentHover: "#ffd685", AccentSoft: "#47423a", AccentInk: "#1f2430", Selection: "#ffcc6633", SynKeyword: "#ffa659", SynString: "#d5ff80", SynNumber: "#dfbfff", SynComment: "#6c7a8b", SynFunction: "#ffd173", SynType: "#73d0ff", SynProperty: "#95e6cb"},
	},
	"kanagawa": {
		Colors{Bed: "#e7dba0", BedHover: "#ded39c", Paper: "#f2ecbc", Surface: "#f5f0cb", SurfaceHover: "#eae5c4", Code: "#e5ddb0", Ink: "#545464", InkMuted: "#716e61", InkFaint: "#8a8980", Line: "#dcd5ac", LineSoft: "#e7e0b4", Accent: "#4d699b", AccentHover: "#415984", AccentSoft: "#dedcb8", AccentInk: "#ffffff", Selection: "#4d699b26", SynKeyword: "#624c83", SynString: "#6f894e", SynNumber: "#b35b79", SynComment: "#8a8980", SynFunction: "#4d699b", SynType: "#597b75", SynProperty: "#77713f"},
		Colors{Bed: "#16161d", BedHover: "#222226", Paper: "#1f1f28", Surface: "#2a2a37", SurfaceHover: "#363640", Code: "#2a2a37", Ink: "#dcd7ba", InkMuted: "#c8c093", InkFaint: "#727169", Line: "#363646", LineSoft: "#2a2a37", Accent: "#7e9cd8", AccentHover: "#98b0e0", AccentSoft: "#303648", AccentInk: "#1f1f28", Selection: "#7e9cd833", SynKeyword: "#957fb8", SynString: "#98bb6c", SynNumber: "#d27e99", SynComment: "#727169", SynFunction: "#7e9cd8", SynType: "#7aa89f", SynProperty: "#e6c384"},
	},
}

// Palettes lists the palette ids in the order Preferences shows them.
var Palettes = []string{"paper", "warm", "sage", "slate", "contrast", "solarized", "gruvbox", "nord", "dracula", "catppuccin", "rose-pine", "tokyo-night", "one", "github", "everforest", "ayu", "kanagawa"}
