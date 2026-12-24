package scaffold

// De bestanden die de app bij een recept schrijft, omdat de generator ze niet geeft: een eerste programma met een
// eerste test. Plaatshouders als <package> vult expand in.

func nodeFiles(p Params) map[string]string {
	return expandAll(p, map[string]string{
		"package.json": `{
  "name": "<package>",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "main": "dist/index.js",
  "types": "dist/index.d.ts",
  "scripts": {
    "build": "tsc",
    "start": "node dist/index.js",
    "test": "node --import tsx --test \"src/**/*.test.ts\""
  }
}
`,
		"tsconfig.json": `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "NodeNext",
    "moduleResolution": "NodeNext",
    "rootDir": "src",
    "outDir": "dist",
    "declaration": true,
    "strict": true,
    "skipLibCheck": true
  },
  "include": ["src"],
  "exclude": ["src/**/*.test.ts"]
}
`,
		"src/index.ts": `export function greet(name: string): string {
  return ` + "`Hello, ${name}!`" + `;
}
`,
		"src/index.test.ts": `import assert from 'node:assert/strict';
import { test } from 'node:test';

import { greet } from './index.js';

test('greets by name', () => {
  assert.equal(greet('world'), 'Hello, world!');
});
`,
	})
}

func goFiles(p Params) map[string]string {
	switch p.Choice {
	case "library":
		return map[string]string{
			goPackage(p) + ".go": "// Package " + goPackage(p) + " is the start of " + p.Name + ".\npackage " + goPackage(p) + `

// Greet says hello to name.
func Greet(name string) string {
	return "Hello, " + name + "!"
}
`,
			goPackage(p) + "_test.go": "package " + goPackage(p) + `

import "testing"

func TestGreet(t *testing.T) {
	if got := Greet("world"); got != "Hello, world!" {
		t.Errorf("Greet() = %q", got)
	}
}
`,
		}
	case "http":
		return map[string]string{
			"main.go": `package main

import (
	"log"
	"net/http"
)

func newServer() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	return mux
}

func main() {
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", newServer()))
}
`,
			"main_test.go": `package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Errorf("GET /health = %d %q", rec.Code, rec.Body.String())
	}
}
`,
		}
	default:
		return map[string]string{
			"main.go": `package main

import "fmt"

func greeting(name string) string {
	return "Hello, " + name + "!"
}

func main() {
	fmt.Println(greeting("world"))
}
`,
			"main_test.go": `package main

import "testing"

func TestGreeting(t *testing.T) {
	if got := greeting("world"); got != "Hello, world!" {
		t.Errorf("greeting() = %q", got)
	}
}
`,
		}
	}
}

// goPackage is de naam van het Go-package van een bibliotheek: de module zonder liggende streepjes.
func goPackage(p Params) string {
	name := make([]rune, 0, len(p.Module))
	for _, r := range p.Module {
		if r != '_' {
			name = append(name, r)
		}
	}

	return string(name)
}

const pythonInit = `"""<package>."""


def greet(name: str) -> str:
    return f"Hello, {name}!"


def main() -> None:
    print(greet("world"))
`

const pythonTest = `from <module> import greet


def test_greet() -> None:
    assert greet("world") == "Hello, world!"
`

func pythonFiles(p Params) map[string]string {
	return expandAll(p, map[string]string{
		"src/<module>/__init__.py": pythonInit,
		"tests/test_<module>.py":   pythonTest,
	})
}

func venvFiles(p Params) map[string]string {
	return expandAll(p, map[string]string{
		"pyproject.toml": `[build-system]
requires = ["setuptools>=69"]
build-backend = "setuptools.build_meta"

[project]
name = "<package>"
version = "0.1.0"
requires-python = ">=3.10"
dependencies = []

[project.optional-dependencies]
dev = ["pytest>=8"]

[project.scripts]
<package> = "<module>:main"

[tool.setuptools.packages.find]
where = ["src"]
`,
		"src/<module>/__init__.py": pythonInit,
		"tests/test_<module>.py":   pythonTest,
	})
}

func fastAPIFiles(Params) map[string]string {
	return map[string]string{
		"main.py": `from fastapi import FastAPI

app = FastAPI()


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok"}
`,
		"tests/test_main.py": `from fastapi.testclient import TestClient

from main import app

client = TestClient(app)


def test_health() -> None:
    response = client.get("/health")
    assert response.status_code == 200
    assert response.json() == {"status": "ok"}
`,
		// Een conftest.py in de root zet die map op het importpad van pytest, zodat de tests main vinden.
		"conftest.py": "",
	}
}

func expandAll(p Params, files map[string]string) map[string]string {
	out := make(map[string]string, len(files))
	for path, content := range files {
		out[expand(path, p)] = expand(content, p)
	}

	return out
}

// De Dockerfiles, per soort project. Ze bouwen in een eerste stap en draaien in een kleine tweede.

const dockerGo = `FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/app .

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
`

const dockerStatic = `FROM node:22 AS build
WORKDIR /src
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:alpine
# Angular puts the site in dist/<package>/browser, Vite in dist: copy the one that applies.
COPY --from=build /src/dist /usr/share/nginx/html
`

const dockerNode = `FROM node:22 AS build
WORKDIR /src
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build && npm prune --omit=dev

FROM node:22-slim
WORKDIR /app
COPY --from=build /src/node_modules ./node_modules
COPY --from=build /src/dist ./dist
COPY package.json ./
CMD ["node", "dist/main.js"]
`

const dockerDotNet = `FROM mcr.microsoft.com/dotnet/sdk:<version> AS build
WORKDIR /src
COPY . .
RUN dotnet publish src/<Name> -c Release -o /out

FROM mcr.microsoft.com/dotnet/aspnet:<version>
WORKDIR /app
COPY --from=build /out .
ENTRYPOINT ["dotnet", "<Name>.dll"]
`

const dockerSpring = `FROM eclipse-temurin:<version> AS build
WORKDIR /src
COPY . .
RUN ./mvnw -B -DskipTests package

FROM eclipse-temurin:<version>-jre
COPY --from=build /src/target/*.jar /app.jar
ENTRYPOINT ["java", "-jar", "/app.jar"]
`

const dockerFastAPI = `FROM ghcr.io/astral-sh/uv:python3.13-bookworm-slim
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev
COPY . .
CMD ["uv", "run", "--no-dev", "fastapi", "run", "main.py", "--port", "8000"]
`

const dockerDjango = `FROM ghcr.io/astral-sh/uv:python3.13-bookworm-slim
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev
COPY . .
CMD ["uv", "run", "--no-dev", "python", "manage.py", "runserver", "0.0.0.0:8000"]
`
