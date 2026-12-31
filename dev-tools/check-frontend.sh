#!/usr/bin/env bash
# check-frontend.sh — lokale Qualitätsprüfung für mcmp-frontend
#
# Ausführen aus dem Projektverzeichnis (oder einem Unterordner):
#   ./check-frontend.sh [Optionen]
#   ../dev-tools/check-frontend.sh [Optionen]

set -uo pipefail

find_project_root() {
  local dir="$PWD"
  while [ "$dir" != "/" ]; do
    if [ -f "$dir/package.json" ]; then
      printf '%s\n' "$dir"
      return 0
    fi
    dir="$(dirname "$dir")"
  done
  return 1
}

if ! PROJECT_DIR="$(find_project_root)"; then
  printf '✘ Kein package.json gefunden – bitte aus dem Projektverzeichnis starten (aktuell: %s)\n' "$PWD" >&2
  exit 1
fi
cd "$PROJECT_DIR"

printf 'Projekt: %s\n' "$PROJECT_DIR"

if [ -t 1 ]; then
  BOLD=$'\033[1m'; RED=$'\033[31m'; GREEN=$'\033[32m'
  BLUE=$'\033[34m'; RESET=$'\033[0m'
else
  BOLD=""; RED=""; GREEN=""; BLUE=""; RESET=""
fi

fix=0
build=0
skip_tests=0
run_audit=1
run_security=0

usage() {
  cat <<'EOF'
Verwendung: ./check-frontend.sh [Optionen]

Optionen:
  -f, --fix        Prettier und ESLint vor der Prüfung automatisch korrigieren
  -b, --build      zusätzlich Production-Build, WAR und Artefakt-Prüfung (npm run build:war)
      --no-test    Vitest überspringen
      --no-audit   npm audit überspringen
      --security   OWASP dependency-check zusätzlich ausführen (benötigt CLI, siehe package.json)
  -h, --help       diese Hilfe

Geprüft wird: Node/npm-Version (engines), Dependencies (npm ls), Route-Map,
Prettier, ESLint, vue-tsc (App, Node, Tests), Vitest, npm audit
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    -f|--fix)   fix=1 ;;
    -b|--build) build=1 ;;
    --no-test)  skip_tests=1 ;;
    --no-audit) run_audit=0 ;;
    --security) run_security=1 ;;
    -h|--help)  usage; exit 0 ;;
    *)
      printf '%sUnbekannte Option: %s%s\n' "$RED" "$1" "$RESET" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

if [ ! -d node_modules ]; then
  printf '%snode_modules fehlt. Bitte zuerst "npm ci" ausführen.%s\n' "$RED" "$RESET" >&2
  exit 1
fi

failure_count=0
failed_steps=()

run_step() {
  local label="$1"
  shift
  printf '\n%s▶ %s%s\n' "$BLUE" "$label" "$RESET"
  local start=$SECONDS
  "$@"
  local status=$?
  local elapsed=$((SECONDS - start))
  if [ "$status" -eq 0 ]; then
    printf '%s✔ %s (%ds)%s\n' "$GREEN" "$label" "$elapsed" "$RESET"
  else
    printf '%s✘ %s fehlgeschlagen (Exit %d, %ds)%s\n' "$RED" "$label" "$status" "$elapsed" "$RESET"
    failure_count=$((failure_count + 1))
    failed_steps+=("$label")
  fi
}

# Prüft die lokale Node-/npm-Version gegen die "engines"-Angaben in package.json.
check_versions() {
  local npm_version
  npm_version="$(npm --version 2>/dev/null || true)"

  node --input-type=module -e '
    import fs from "node:fs";

    const pkg = JSON.parse(fs.readFileSync("package.json", "utf8"));
    const engines = pkg.engines ?? {};
    const actualVersions = {
      node: process.versions.node,
      npm: process.argv[1] ?? "",
    };

    const parseVersion = (value) =>
      value
        .replace(/^v/, "")
        .split(".")
        .map((part) => Number.parseInt(part, 10));

    const compare = (a, b) => {
      const length = Math.max(a.length, b.length);
      for (let i = 0; i < length; i++) {
        const left = a[i] ?? 0;
        const right = b[i] ?? 0;
        if (left !== right) return left < right ? -1 : 1;
      }
      return 0;
    };

    let failed = false;

    for (const [name, range] of Object.entries(engines)) {
      const actual = actualVersions[name];
      if (!actual) continue;

      for (const token of String(range).trim().split(/\s+/)) {
        const match = token.match(/^(>=|<=|>|<|=)?v?(\d+(?:\.\d+)*)$/);
        if (!match) continue;

        const operator = match[1] ?? "=";
        const result = compare(parseVersion(actual), parseVersion(match[2]));
        const ok =
          operator === ">="
            ? result >= 0
            : operator === "<="
              ? result <= 0
              : operator === ">"
                ? result > 0
                : operator === "<"
                  ? result < 0
                  : result === 0;

        if (!ok) {
          console.error(
            `✘ ${name} ${actual} erfüllt nicht engines "${range}"`
          );
          failed = true;
          break;
        }
      }
    }

    if (failed) process.exit(1);
    console.log(
      `node ${actualVersions.node}, npm ${actualVersions.npm || "?"} ok`
    );
  ' "$npm_version"
}

# Stellt sicher, dass installierte Pakete zu package.json/Lockfile passen.
check_dependencies() {
  local output
  if output="$(npm ls --depth=0 2>&1)"; then
    return 0
  fi
  printf '%s\n' "$output" >&2
  return 1
}

# Generiert route-map.d.ts über das Vue-Router/Vite-Plugin, falls es fehlt
# (z. B. in einer frischen CI-Umgebung). Es wird kein Build-Output geschrieben.
ensure_route_map() {
  if [ -f route-map.d.ts ]; then
    printf 'route-map.d.ts vorhanden.\n'
    return 0
  fi

  printf 'route-map.d.ts fehlt – generiere über Vue-Router/Vite-Plugin ...\n'
  node --input-type=module -e '
    import { build } from "vite";

    await build({
      logLevel: "warn",
      build: {
        write: false,
        emptyOutDir: false,
      },
    });
  '

  if [ ! -f route-map.d.ts ]; then
    printf 'route-map.d.ts wurde nicht erzeugt.\n' >&2
    return 1
  fi
}

# Prüft die erwarteten Build-Artefakte nach "npm run build:war".
check_build_artifacts() {
  local missing=()
  local file

  for file in \
    build/mcmp-frontend.war \
    dist/index.html \
    dist/application.cdx.json \
    dist/META-INF/version.txt; do
    if [ ! -f "$file" ]; then
      missing+=("$file")
    fi
  done

  if [ "${#missing[@]}" -gt 0 ]; then
    printf 'Fehlende Build-Artefakte:\n' >&2
    printf '  - %s\n' "${missing[@]}" >&2
    return 1
  fi
  return 0
}

run_step "Node/npm Version (engines)" check_versions
run_step "Dependencies (npm ls)"      check_dependencies
run_step "Route Map (route-map.d.ts)" ensure_route_map

if [ "$fix" -eq 1 ]; then
  run_step "Prettier (fix)" npm run format:fix
  run_step "ESLint (fix)"   npm run lint:eslint -- --fix
fi

run_step "Prettier"                        npm run format:check
run_step "ESLint"                          npm run lint:eslint
run_step "TypeScript (App + Node + Tests)" npm run typecheck

if [ "$skip_tests" -eq 0 ]; then
  run_step "Vitest" npm test --silent
fi

if [ "$run_audit" -eq 1 ]; then
  run_step "npm audit" npm run audit
fi

if [ "$run_security" -eq 1 ]; then
  run_step "OWASP dependency-check" npm run security:check
fi

if [ "$build" -eq 1 ]; then
  run_step "Build + WAR" npm run build:war
  run_step "Build-Artefakte" check_build_artifacts
fi

printf '\n%s=== Zusammenfassung ===%s\n' "$BOLD" "$RESET"
if [ "$failure_count" -eq 0 ]; then
  printf '%s✔ Alle Prüfungen bestanden%s\n' "$GREEN" "$RESET"
  exit 0
fi

printf '%s✘ %d Prüfung(en) fehlgeschlagen:%s\n' "$RED" "$failure_count" "$RESET"
for step in "${failed_steps[@]}"; do
  printf '  - %s\n' "$step"
done
exit 1