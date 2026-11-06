// @paqad-rule-script
// rule_id: RL-cc6b
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A text mentioning a color in a string or comment is flagged, and so is an identifier named after a color where a color goes (color: red). A var() fallback is read as a value, so var(--color-text, black) is flagged. A hex-shaped link anchor, a to attribute in JSX, url(#id) and a CSS id selector are not. Every text file under packages/view/src and packages/view/public is read, except packages/view/public/fonts; a binary is not. An HTML character reference (&#9675;) is not a color, and neither is a hex that is the whole text of a code element in HTML, which shows the value and paints nothing. A color name is seen only where a color goes: as the value of a color, background, border, outline, shadow, filter, fill, stroke, canvas fillStyle or strokeStyle, text-decoration or column-rule key, a custom property, or setProperty. const c = 'red', '1px solid red' under another key, a value on the next line, a hex under a hash key, and a color name in an unkeyed JSON value are left to review, as are the keywords transparent and currentColor and system colors. A filter key that holds a color name for another reason is flagged."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/(?:src|public)\//;
const FONTS = /^packages\/view\/public\/fonts\//;
const BINARY = /\.(png|jpe?g|gif|webp|avif|ico|pdf|woff2?|ttf|otf|eot|zip|gz|tgz|mp3|mp4|webm|wasm)$/i;
const STYLE = /\.(css|scss|sass|less|styl)$/;
const TOKENS = 'packages/view/src/tokens.css';
const HEX = /#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![0-9a-z_-])/gi;
const FUNCTION = /(?<![\w-])(?:(?:rgba?|hsla?|oklch|oklab|lab|lch|hwb|color-mix)\s*\(|color\(\s*(?:srgb|srgb-linear|display-p3|a98-rgb|prophoto-rgb|rec2020|xyz|xyz-d50|xyz-d65)(?![\w-]))/gi;
const NOT_A_COLOR_BEFORE = /(?:\b(?:href|hash|xlinkHref)\s*[=:]\s*\{?\s*["'`]?|url\(\s*["']?|&)$/;
const MARKUP = /\.html?$/;
const JSX_TO_BEFORE = /(?:^\s*|<[\w.]+\s(?:[^<>]*\s)?)to=\{?["'`]?$/;
const SET_PROPERTY = /\.setProperty\(\s*["'`][\w-]+["'`]\s*,\s*(?:"([^"]*)"|'([^']*)'|`([^`]*)`)/gi;
const COLOR_PLACE = /(?:^|[^\w-])(?:[\w-]*color|background[\w-]*|border[\w-]*|outline[\w-]*|box-?shadow|text-?shadow|(?:backdrop-?)?filter|fill(?:Style)?|stroke(?:Style)?|text-?decoration[\w-]*|column-?rule[\w-]*|--[\w-]+)["'`]?\s*[:=]\s*\{?\s*(?:"([^"]*)"|'([^']*)'|`([^`]*)`|([^;{}"'`]*))/gi;
const NOT_A_NAME = /url\([^)]*\)|var\(\s*--[\w-]+/gi;
const NAMED = new RegExp(`(?<![\\w-])(?:${'aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen'.split(' ').join('|')})(?![\\w-])`, 'gi');
const SELECTOR_AFTER = /^[^;:{}]*\{/;

function namedColors(line) {
  return [...line.matchAll(COLOR_PLACE), ...line.matchAll(SET_PROPERTY)].flatMap((place) => {
    const value = place[1] ?? place[2] ?? place[3] ?? place[4] ?? '';
    return [...value.replace(NOT_A_NAME, '').matchAll(NAMED)];
  });
}

function isShownLabel(before, after) {
  return before.endsWith('<code>') && after.startsWith('</code>');
}

function isColorHex(line, match, css, jsx, markup) {
  const before = line.slice(0, match.index);
  if (markup && isShownLabel(before, line.slice(match.index + match[0].length))) return false;
  if (NOT_A_COLOR_BEFORE.test(before) || (jsx && JSX_TO_BEFORE.test(before))) return false;
  return !(css && SELECTOR_AFTER.test(line.slice(match.index + match[0].length)));
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || FONTS.test(file) || BINARY.test(file) || file === TOKENS) continue;
  const css = STYLE.test(file);
  const jsx = /\.[jt]sx$/.test(file);
  readFileSync(join(projectRoot, file), 'utf8').split('\n').forEach((line, i) => {
    const hexes = [...line.matchAll(HEX)].filter((m) => isColorHex(line, m, css, jsx, MARKUP.test(file)));
    for (const m of [...hexes, ...line.matchAll(FUNCTION), ...namedColors(line)]) {
      findings.push({
        file,
        line: i + 1,
        message: `Color literal '${m[0]}' outside tokens.css. Fix: use a color token from packages/view/src/tokens.css.`,
        severity: 'high',
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cc6b', kind: 'deterministic', findings }));
