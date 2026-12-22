# bash-readonly.awk — does this command only read? Exit 0: yes. Exit 1: it
# writes, or this program cannot tell.
#
#   printf '%s' "$command" | awk -f bash-readonly.awk
#
# phase-guard.sh asks it about a command that names a protected path: listing or
# printing one changes nothing. An unknown command, option or piece of shell
# syntax is a "no", so what is missing here costs a refusal, never a write.
#
# Read as code: quotes, backslashes, comments, the separators ; & | newline, and
# redirects (only to /dev/null or another descriptor). Command substitution,
# subshells, heredocs, loops and assignments are a "no".
# POSIX awk only (macOS ships the BSD one). Covered by scripts/tests/phase-guard.test.sh.

function no() { failed = 1; exit 1 }

function endword() {
  if (inword) { w[++n] = word; q[n] = quoted }
  word = ""; inword = 0; quoted = 0
}

function has(re,   k) {
  for (k = 2; k <= n; k++) if (w[k] ~ re) return 1
  return 0
}

# One simple command: w[1..n].
function command(   k, c, scripts) {
  endword()
  if (n == 0) return
  c = w[1]
  if (c !~ /^(ls|cat|head|tail|wc|grep|egrep|fgrep|stat|diff|cmp|cut|tr|nl|jq|test|\[|echo|printf|pwd|cd|true|false|:|basename|dirname|realpath|readlink|du|md5|md5sum|shasum|sha256sum|rg|sort|uniq|sed|find|git)$/) no()
  if (c ~ /^(rg|sort|uniq|sed|find|git)$/ && has("[${]")) {
    # An expansion could turn into an option; a sed address may hold a "$".
    if (c != "sed" || has("[{]") || has("[$][^,p]")) no()
  }
  if (c == "printf" && has("^-v")) no()
  if (c == "rg" && has("^--(pre|hostname-bin)")) no()
  if (c == "sort" && (has("^-[^-]*o") || has("^--(o|co)"))) no()
  if (c == "uniq") for (k = 2; k <= n; k++) if (w[k] !~ /^-/) no()
  if (c == "find" && has("^-(exec|ok|delete|fprint|fls)")) no()
  if (c == "git") {
    k = 2
    while (k <= n && (w[k] == "-C" || w[k] == "--no-pager")) k += (w[k] == "-C") ? 2 : 1
    if (k > n || w[k] !~ /^(status|diff|log|show|ls-files|ls-tree|blame|rev-parse|cat-file|grep|merge-base|describe)$/) no()
    if (has("^(-O|--ou|--op|--ext|--text|--filters)")) no()
  }
  if (c == "sed") {
    # Printing only: -n and one script made of `<address>p`.
    if (!has("^-n[Er]?$") && !has("^-[Er]n$")) no()
    for (k = 2; k <= n; k++) {
      if (w[k] ~ /^-/) { if (w[k] !~ /^-(n|E|r|nE|nr|En|rn)$/) no() }
      else if (!scripts++ && w[k] !~ /^(([0-9]+|[$]|\/[^\/]*\/)(,([0-9]+|[$]|\/[^\/]*\/))?p;?)+$/) no()
    }
  }
  for (k = 1; k <= n; k++) delete w[k]
  n = 0
}

{ src = src (NR > 1 ? "\n" : "") $0 }

END {
  if (failed) exit 1
  len = length(src)
  if (len > 4000) exit 1
  for (i = 1; i <= len; i++) {
    ch = substr(src, i, 1); nx = substr(src, i + 1, 1)
    if (ch == "\\") {
      i++
      if (nx != "\n") { word = word nx; inword = 1 }
    } else if (ch == "'") {
      j = index(substr(src, i + 1), "'")
      if (!j) no()
      word = word substr(src, i + 1, j - 1); inword = 1
      i += j
    } else if (ch == "\"") {
      inword = 1
      for (i++; i <= len; i++) {
        ch = substr(src, i, 1)
        if (ch == "\"") break
        if (ch == "`" || (ch == "$" && substr(src, i + 1, 1) == "(")) no()
        if (ch == "\\") {
          nx = substr(src, i + 1, 1)
          if (nx ~ /[$`"\\]/) { i++; ch = nx }
        }
        word = word ch
      }
      if (i > len) no()
    } else if (ch == "`" || ch == "(" || ch == ")" || (ch == "$" && nx ~ /["'(]/)) {
      no()
    } else if (ch == ">") {
      # A descriptor number or "&" just before it belongs to the redirect.
      if (word ~ /^[0-9]$/) { word = ""; inword = 0 }
      endword()
      rest = substr(src, i + 1)
      if (match(rest, /^&[0-9]/) || match(rest, /^>?[ \t]*\/dev\/null/)) {
        i += RLENGTH
        if (substr(src, i + 1, 1) !~ /^[ \t\n;|&]?$/) no()
      } else no()
    } else if (ch == "<") {
      if (nx == "<" || nx == "(" || nx == ">" || nx == "&") no()
      endword()
    } else if (ch == "&" && nx == ">") {
      endword()
    } else if (ch == ";" || ch == "&" || ch == "|" || ch == "\n") {
      command()
    } else if (ch == " " || ch == "\t") {
      endword()
    } else if (ch == "#" && !inword) {
      while (i < len && substr(src, i + 1, 1) != "\n") i++
    } else {
      word = word ch; inword = 1
    }
  }
  command()
}
