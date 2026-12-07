package services

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Een naam die sterk op een bekend pakket lijkt (104): een tikfout of verzonnen variant die iemand
// anders geregistreerd kan hebben. De lijsten zijn bewust klein en de regels streng: liever een
// gemiste naam dan een melding bij elk gewoon pakket. Er gaat niets naar een register.

const (
	// minLookalikeSwap is hoe lang een bekende naam minstens is voor verwisselde letters en voor
	// verschillen in scheidingstekens of gelijkende tekens.
	minLookalikeSwap = 5
	// minLookalikeEdit is dat voor een teken meer, minder of anders.
	minLookalikeEdit = 6
)

// knownPackages zijn veelgebruikte pakketten per ecosysteem. Ook gewone buren van een bekende naam
// (preact, enquirer, tslint) staan erin: wat hier staat, wordt nooit gemeld.
var knownPackages = map[ecosystem][]string{
	ecoNPM: strings.Fields(`
		lodash express react react-dom preact axios chalk commander debug moment request dotenv webpack
		rollup esbuild vite vitest jest mocha eslint tslint prettier typescript nodemon cross-env
		node-fetch classnames redux react-redux react-router react-router-dom zustand jquery bootstrap
		tailwindcss postcss autoprefixer socket.io mongoose mongodb sequelize prisma jsonwebtoken bcrypt
		bcryptjs passport body-parser cookie-parser nodemailer puppeteer playwright cheerio inquirer
		enquirer yargs minimist rimraf semver server fs-extra chokidar bluebird underscore ramda date-fns
		dayjs colors color winston nanoid immer formik electron fastify svelte
		@angular/core @types/node @babel/core @nestjs/core @vue/compiler-sfc`),
	ecoComposer: strings.Fields(`
		laravel/framework laravel/sanctum laravel/tinker livewire/livewire filament/filament
		symfony/console symfony/http-foundation guzzlehttp/guzzle monolog/monolog phpunit/phpunit
		pestphp/pest phpstan/phpstan larastan/larastan nesbot/carbon doctrine/orm doctrine/dbal
		mockery/mockery fakerphp/faker vlucas/phpdotenv ramsey/uuid league/flysystem
		spatie/laravel-permission barryvdh/laravel-debugbar friendsofphp/php-cs-fixer`),
	ecoGo: strings.Fields(`
		github.com/sirupsen/logrus github.com/spf13/cobra github.com/spf13/viper github.com/gin-gonic/gin
		github.com/stretchr/testify github.com/gorilla/mux github.com/gorilla/websocket github.com/google/uuid
		github.com/labstack/echo github.com/gofiber/fiber github.com/go-chi/chi github.com/jackc/pgx
		github.com/go-sql-driver/mysql github.com/redis/go-redis github.com/urfave/cli go.uber.org/zap
		gorm.io/gorm golang.org/x/crypto golang.org/x/net golang.org/x/sync google.golang.org/grpc
		gopkg.in/yaml.v3 github.com/burntsushi/toml github.com/golang-jwt/jwt github.com/rs/zerolog`),
	ecoPyPI: strings.Fields(`
		requests urllib3 numpy pandas scipy matplotlib django flask fastapi uvicorn gunicorn pydantic
		sqlalchemy celery redis boto3 botocore pytest setuptools wheel six certifi charset-normalizer
		python-dateutil pyyaml click jinja2 markupsafe werkzeug beautifulsoup4 selenium scrapy pillow
		cryptography paramiko psycopg2 pymongo httpx aiohttp tensorflow torch scikit-learn openai
		anthropic colorama tqdm rich black ruff mypy poetry python-dotenv`),
	ecoCargo: strings.Fields(`
		serde serde-json serde-derive tokio rand regex regress clap anyhow thiserror reqwest request
		hyper axum actix-web tracing tracing-subscriber chrono uuid futures itertools once-cell
		lazy-static libc syn quote proc-macro2 bytes parking-lot crossbeam rayon walkdir tempfile
		bitflags indexmap hashbrown smallvec diesel sqlx tonic prost rustls openssl env-logger`),
	ecoNuGet: strings.Fields(`
		newtonsoft.json serilog serilog.aspnetcore nlog log4net dapper automapper autofac mediatr polly
		fluentvalidation fluentassertions xunit nunit moq nsubstitute swashbuckle.aspnetcore restsharp
		csvhelper humanizer bogus npgsql mysqlconnector stackexchange.redis benchmarkdotnet
		identitymodel hangfire masstransit quartz`),
}

func lookalikePattern(name, known string) string {
	return clipSmell(name + " looks like " + known)
}

// lookalike is het bekende pakket waar name sterk op lijkt, of "".
func lookalike(eco ecosystem, name string) string {
	candidate := lookalikeForm(eco, name)
	owner := packageOwner(eco, candidate)
	for _, known := range knownPackages[eco] {
		// Binnen de scope, vendor of eigenaar van een bekend pakket kiest die zelf de namen.
		form := lookalikeForm(eco, known)
		if form == candidate || (owner != "" && owner == packageOwner(eco, form)) {
			return ""
		}
	}
	for _, known := range knownPackages[eco] {
		if similarNames(candidate, lookalikeForm(eco, known)) {
			return known
		}
	}

	return ""
}

// majorSuffix is de hoofdversie aan het eind van een Go-module.
var majorSuffix = regexp.MustCompile(`/v\d+$`)

// lookalikeForm is de naam zoals hij vergeleken wordt: kleine letters, en een Go-module zonder zijn
// hoofdversie.
func lookalikeForm(eco ecosystem, name string) string {
	name = strings.ToLower(canonicalPackage(eco, name))
	if eco == ecoGo {
		name = majorSuffix.ReplaceAllString(name, "")
	}

	return name
}

// packageOwner is het deel van de naam dat het register aan één eigenaar geeft, of "".
func packageOwner(eco ecosystem, name string) string {
	switch eco {
	case ecoNPM:
		if scope, _, ok := strings.Cut(name, "/"); ok {
			return scope
		}
	case ecoComposer:
		vendor, _, _ := strings.Cut(name, "/")

		return vendor
	case ecoGo:
		return path.Dir(name)
	case ecoNuGet:
		// Alleen de gereserveerde voorvoegsels; andere eerste delen zijn vrij te kiezen.
		if first, _, ok := strings.Cut(name, "."); ok && (first == "microsoft" || first == "system") {
			return first
		}
	case ecoPyPI, ecoCargo:
	}

	return ""
}

// skeleton laat weg wat in een naam nauwelijks opvalt: scheidingstekens, 0 voor o, 1 voor l en rn
// voor m.
var skeleton = strings.NewReplacer("-", "", "_", "", ".", "", "0", "o", "1", "l", "rn", "m")

// similarNames zegt of name sterk op known lijkt: alleen in gelijkende tekens anders, twee buren
// verwisseld, of één teken verschil. Een verschil in alleen een cijfer is een versie (boto3,
// psycopg2, yaml.v2) en telt niet.
func similarNames(name, known string) bool {
	if name == known || len(known) < minLookalikeSwap {
		return false
	}
	if skeleton.Replace(name) == skeleton.Replace(known) {
		return true
	}

	// Wat er overblijft tussen het gelijke begin en het gelijke eind.
	x, y := []rune(name), []rune(known)
	for len(x) > 0 && len(y) > 0 && x[0] == y[0] {
		x, y = x[1:], y[1:]
	}
	for len(x) > 0 && len(y) > 0 && x[len(x)-1] == y[len(y)-1] {
		x, y = x[:len(x)-1], y[:len(y)-1]
	}

	if len(x) == 2 && len(y) == 2 {
		return x[0] == y[1] && x[1] == y[0]
	}
	if len(x) > 1 || len(y) > 1 || len(known) < minLookalikeEdit {
		return false
	}

	return !slices.ContainsFunc(slices.Concat(x, y), unicode.IsDigit)
}
