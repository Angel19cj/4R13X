# ARTEX — Plan de implementación de brechas (vs Strix)

> Qué construir para cerrar lo que Strix tiene y ARTEX todavía no, **sin perder
> el foso de ARTEX**: human-in-the-loop, scope/deny gates, budgets, evidencia
> atada a tráfico y privacy gateway. Todo lo nuevo entra **detrás de los gates
> existentes**; nada se auto-autoriza.

**Estado**: propuesta. **Base**: comparación ARTEX ↔ `usestrix/strix`
(`docs/COMPARISON.md` si se genera). **Regla de oro**: tomar de Strix la *baja
fricción dev-facing*, mantener los frenos de ARTEX.

Leyenda de prioridad: 🥇 alto retorno · 🥈 medio · 🥉 posicionamiento.

---

## Resumen de brechas

| # | Brecha | Prioridad | Esfuerzo | Estado actual en ARTEX |
|---|--------|-----------|----------|------------------------|
| 1 | Ingesta directa de target: repo / OpenAPI / Postman | 🥇 | M | `intercept/target_*` solo *extrae* targets de actividad; no ingiere repo/spec |
| 2 | GitHub Action "ARTEX como gate de PR" + `--diff-scope` + exit-code | 🥇 | M | HECHO (action.yml + SARIF + fail-on + diff-scope) |
| 3 | Auto-remediación como PR (finding → fix diff → PR) | 🥇 | M-L | HECHO (skill `autofix` gated; PR revisado por humano) |
| 4 | Breadth de proveedores LLM + login por suscripción | 🥈 | M | PARCIAL (router de alias provider/model HECHO; subscription login = diseño) |
| 5 | Mapeo a compliance en el reporte (SOC2/ISO 27001/PCI) | 🥈 | S | HECHO (`report/compliance.go`, `?compliance=1`) |
| 6 | Time-to-first-scan: instalador 1-línea + visor ligero | 🥉 | S | HECHO (demo target + first-scan.sh + README) |
| 7 | Benchmark público reproducible | 🥉 | M | HECHO (benchmarks/ reproducible; cifras por reviewer) |

Esfuerzo: S ≈ 1-2 días · M ≈ 3-7 días · L ≈ 1-2 semanas.

---

## 1. 🥇 Ingesta directa de target (repo / OpenAPI / Postman)

**Objetivo**: pasar de "configura scope" a "apunta y corre". Un target puede ser
un directorio de código, una URL de repo Git, un `openapi.yaml`/`swagger.json` o
una colección Postman; ARTEX construye la superficie inicial a partir de ahí y la
siembra en el grafo de activos.

**Estado actual**: `intercept/target_extract.go` / `target_command.go` descubren
targets observando la actividad del agente (URLs/IPs en argv/curl). No existe un
*adaptador de entrada* que acepte un repo o una especificación como punto de
partida.

**Diseño**
- Nueva interfaz `TargetSource` con implementaciones:
  - `dir` — directorio local de código (monta read-only en el worker).
  - `git` — clona `https://…/repo(.git)` o `org/repo` a un workspace efímero.
  - `openapi` — parsea OpenAPI 2/3 (YAML/JSON) → lista de endpoints
    (método, path, params, auth) → nodos del **grafo de activos**.
  - `postman` — parsea colección v2.1 (o `postman://<uuid>` vía API con token
    en `.env`) → requests → nodos del grafo.
  - `target-list` — fichero con múltiples targets (uno por línea).
- Cada fuente emite `[]Target` + *anchors* para el grafo de exploración, de modo
  que los findings quedan atados al endpoint/archivo de origen.

**Archivos a crear/tocar**
- `intercept/source/` (nuevo): `source.go` (interfaz), `git.go`, `openapi.go`,
  `postman.go`, `dir.go`, `list.go` + tests.
- `server/` — endpoint `POST /api/tasks` acepta `source: {type, ref}`.
- `cmd/artex` — flags `--target`, `--target-list` (ver #2).
- `web/` — en "nueva tarea", selector de tipo de fuente.

**Gobernanza**
- Clonar un repo o llamar a la API de Postman son **acciones de red**: pasan por
  scope/approval igual que cualquier egress. El token de Postman vive en `.env`
  (nunca commiteado; ver memoria de secretos).
- OpenAPI/Postman definen superficie **declarada**, no autorizan tocarla: el
  scope sigue mandando.

**Criterio de aceptación**
- `artex --target ./app` y `--target https://github.com/org/repo` y
  `--target ./openapi.yaml` producen nodos en el grafo de activos y una tarea que
  arranca sin configurar scope a mano.
- Tests unitarios de parseo OpenAPI 3.0/3.1 y Postman 2.1.

---

## 2. 🥇 GitHub Action "ARTEX como gate de PR" (headless + diff-scope)

**Objetivo**: que un equipo use ARTEX en su pipeline — corre en el PR, **acotado
a los archivos cambiados**, y **falla el check** si hay findings sobre un umbral.

**Estado actual**: `.github/workflows/{bot,ci,release}.yml` son el CI **propio**
de ARTEX. `skills/cicd-pentest` es metodología para *auditar* pipelines ajenos —
no es "ARTEX-como-gate". No hay modo headless con exit-code ni `--diff-scope`.

**Diseño**
- **Modo headless** en `cmd/artex`:
  - `--headless` / `-n`: sin UI, log estructurado a stdout, reporte a disco.
  - `--diff-scope <base>..<head>`: limita la superficie a los archivos/endpoints
    tocados por el diff (para fuente `dir`/`git`).
  - `--fail-on <severity>`: exit-code ≠0 si hay findings ≥ severidad.
  - `--budget-*`: budgets de tokens/turnos obligatorios en CI (sin interacción).
- **`action.yml`** (composite o Docker action) que:
  1. levanta runner+worker vía la imagen ghcr,
  2. pasa el checkout como `--target .` + `--diff-scope`,
  3. publica el reporte como artifact y un *summary* en el PR,
  4. respeta `fail-on`.

**Archivos a crear/tocar**
- `action.yml` (raíz) + `docs/github-action.md` con ejemplo `on: pull_request`.
- `cmd/artex/main.go` — flags headless/diff-scope/fail-on.
- `report/` — salida máquina-legible (SARIF además de tu formato) para que
  GitHub muestre anotaciones inline.

**Gobernanza**
- En CI no hay humano: el gate se sustituye por **budgets + scope + deny-list +
  modo pasivo por defecto** (reusar `stealth`/governor). Acciones intrusivas
  quedan deny salvo opt-in explícito en el workflow.
- Documentar que el token del runner (`ARTEX_RUNNER_TOKEN`) va como secret del
  repo, nunca en el YAML.

**Criterio de aceptación**
- Un repo de prueba con un PR vulnerable → el check falla con `--fail-on high` y
  anota el hallazgo inline (SARIF).
- `--diff-scope` reduce el tiempo de scan en PRs grandes (medir).

---

## 3. 🥇 Auto-remediación como PR (finding → fix → PR, bajo HITL)

**Objetivo**: cerrar el loop. Para findings con fix claro (SAST, dependencias,
config), ARTEX **propone un parche** y, con aprobación, abre un PR — la ventaja
sobre el autofix "sin frenos" de Strix es que el nuestro es **gobernado**.

**Estado actual**: `skills/ai-pr-review` (revisa PRs), `skills/gsc-sast`
(audita), `skills/patch-diff`, `docs/ai-pr-review-technology.md`. Piezas sí;
*propose-fix-PR* no.

**Diseño**
- Nueva skill `autofix` (gated) que, dado un finding con `evidence`:
  1. genera un diff candidato mínimo,
  2. lo valida (compila/tests/retest del finding con la evidencia atada),
  3. lo presenta en el panel para **aprobación HITL**,
  4. tras aprobar, abre PR (branch dedicada) vía API Git con token en `.env`.
- Reutiliza el retest del `finding-evidence` para demostrar que el fix cierra el
  hallazgo (antes/después).

**Archivos a crear/tocar**
- `skills/autofix/SKILL.md` (+ `reference.md`) con hard-gates y non-goals.
- `report/` — asociar `fix_candidate` + estado (`proposed/approved/pushed`).
- `server/` + `web/` — acción "proponer fix" con diff y botón de aprobación.

**Gobernanza**
- **Nunca** abre PR sin aprobación explícita (igual que toda acción saliente).
- El fix se valida contra la evidencia; si el retest no pasa, no se propone.
- No toca ramas protegidas; branch efímera, el merge es decisión humana.

**Criterio de aceptación**
- Un finding SAST reproducible → diff propuesto → aprobación → PR abierto con
  antes/después y retest verde adjunto.

---

## 4. 🥈 Breadth de proveedores LLM + login por suscripción

**Objetivo**: bajar la barrera de coste/entrada. Soportar muchos proveedores y
un **login por suscripción** (usar ChatGPT Plus/Claude Pro sin API key).

**Estado actual**: `llmpool`/`llmpolicy` con Anthropic / OpenAI-compatible /
Ollama. El privacy gateway (enmascara IPs al proveedor) es ventaja propia.

**Diseño**
- Router estilo LiteLLM en `llmpool`: un string de modelo
  `provider/model` resuelve credenciales y endpoint (OpenAI, Anthropic, Google,
  Bedrock, Azure, OpenRouter, DeepSeek, Vertex…).
- **Subscription login** opcional (device-flow) → token guardado cifrado en
  `keys/`; modo `subscription/<model>`.
- Mantener **privacy gateway** en el camino de salida para todos los proveedores.

**Archivos a crear/tocar**
- `llmpool/` — tabla de proveedores + resolución de credenciales.
- `llmpolicy/policy.go` — política por proveedor (coste, datos que salen).
- `docs/llm-providers.md`.

**Gobernanza**
- El privacy gateway sigue por delante de todo proveedor nuevo (default-off hoy;
  recomendable on para proveedores de terceros).
- Credenciales solo en `.env`/`keys/`; nunca en logs ni commits.

**Criterio de aceptación**
- Cambiar de proveedor editando solo el string de modelo; el gateway sigue
  enmascarando IPs; subscription login funciona sin API key.

---

## 5. 🥈 Mapeo a compliance en el reporte (SOC2 / ISO 27001 / PCI DSS)

**Objetivo**: que cada finding se mapee a controles de framework — argumento
enterprise que Strix Cloud vende.

**Estado actual**: `report` genera hallazgos con evidencia; sin mapeo a
controles. (Solo `docs/traffic-har.md` menciona algo tangencial.)

**Diseño**
- Tabla de mapeo `OWASP/CWE → {SOC2 CC, ISO 27001 A.x, PCI DSS req}` versionada.
- El reporte añade, por finding, los controles afectados y un apéndice
  "cobertura por framework".

**Archivos a crear/tocar**
- `report/compliance/mapping.yaml` + `report/compliance.go` + tests.
- Plantilla de reporte con sección de compliance (toggle).

**Criterio de aceptación**
- Un reporte de ejemplo muestra por finding sus controles SOC2/ISO/PCI y un
  resumen de cobertura.

---

## 6. 🥉 Time-to-first-scan (onboarding)

**Objetivo**: "de cero a primer scan en 5 minutos".

**Estado actual**: `run.sh` idempotente + imágenes ghcr (`0.7.1+` anónimas).
Falta la narrativa/UX de arranque mínimo.

**Tareas**
- Instalador de una línea para la cara CLI (wrapper que hace pull de la imagen y
  lanza una tarea de ejemplo contra un target de demo in-a-box).
- Quickstart "primer scan" en README apuntando a #1 (`--target`) y #2 (Action).
- Target de demo seguro incluido (app vulnerable local) para probar sin riesgo.

**Criterio de aceptación**
- Un usuario nuevo obtiene un finding de ejemplo en < 5 min sin editar scope.

---

## 7. 🥉 Benchmark público reproducible

**Objetivo**: paridad de credibilidad (Strix se apoya en estrellas/benchmark).

**Estado actual**: `docs/XBOW_BENCHMARK.md`.

**Tareas**
- Suite reproducible (targets vulnerables conocidos) + script de ejecución y
  métricas (findings válidos, falsos positivos, tiempo, coste de tokens).
- Publicar metodología y cifras; CI que la re-corre por release.

**Criterio de aceptación**
- `make bench` (o equivalente) reproduce las cifras publicadas.

---

## Qué NO hacer (mantener el foso)
- **No** adoptar Caido: ya hay MITM propio con grabación.
- **No** mover a SaaS/cloud por defecto ni retirar gates por velocidad: la
  gobernanza HITL + self-hosted + privacy es el diferenciador de ARTEX.
- **No** auto-autorizar nada nuevo (MCP, autofix, ingesta): todo arranca en
  `ask`/`deny` y pasa por scope/approval/budgets.

## Orden sugerido de ejecución
1. **#1 ingesta de target** (desbloquea el flujo dev-facing y #2/#3).
2. **#2 Action + headless + diff-scope** (adopción en CI).
3. **#3 autofix-PR gated** (cierra el loop, diferenciador gobernado).
4. **#4 breadth LLM** → **#5 compliance** → **#6 onboarding** → **#7 benchmark**.

## Progreso

### #1 Ingesta de target — EN CURSO
- [x] **Núcleo de parseo** — paquete `ingest/` (puro, 13 tests verdes): `ParseOpenAPI`
  (3.x + Swagger 2.0, JSON/YAML), `ParsePostman` (v2.x), `ScanFS`/`ScanDir`
  (repo/árbol con cotas y exclusiones), `Detect`/`Parse` (autodetección).
  Filosofía bbot: texto libre inerte, solo campos tipados validados, nada
  auto-scope (host con `{variable}` descartado).
- [x] **Tool de agente** `ingest_surface` (`agent/surface_ingest_tool.go`) — lee
  un OpenAPI/Postman por path (confinamiento reusado de `openBbotOutput`),
  mapea a `assetInputItem` (servers→service, paths→endpoint con params) y los
  mete por `insert_assets` (gate de scope/intercept aplica). Registrado en el
  toolset. Test de mapeo verde.
- [x] **Server/API** — `POST /api/assets/import-surface` (`server/surface_import.go`,
  `perm.Authenticated`): recibe `{task_id, format, filename, content}`, parsea
  con `ingest`, siembra activos `service`/`endpoint` scopeados a la tarea y
  devuelve conteos + resultados/errores por item. Mapeo compartido
  `ingest.Surface.AssetSeeds()` (misma fuente que el tool de agente). Tests de
  rutas/permisos verdes. (Nota: specs muy grandes pueden topar `decodeMaxBytes`
  → 413; subir límite dedicado si hace falta.)
- [x] **Walker confinado para repo/dir** — `ingest_surface` con `scan=true`
  (`agent/surface_ingest_tool.go` → `scanSurfaceDir`): recorre el árbol del
  working dir con `ingest.ScanFS` sobre `os.Root.FS()`, todo bajo
  `RunAsFileToolIdentity` (mismo confinamiento symlink-escape + DAC que los
  demás file-tools); salta `.git`/`node_modules`/`vendor`… y va acotado. Cubre
  `--target ./repo` una vez el repo está en el working dir.
- [x] **Importar codebase (zip) — en vez de git-clone en server.** DECISIÓN: un
  `git clone` desde el server sería una salida de red nueva fuera del egress
  governor (SSRF + bypass del foso); no hay infra de clonado que reusar. El
  camino gobernado para un repo es: el **agente** clona en su sandbox (bajo el
  gate de egress) y usa `ingest_surface scan=true`. Para el operador se entrega
  en su lugar la **subida de un `.zip`** (dato provisto, sin red): `ingest.ScanZip`
  lee el archivo como `fs.FS` virtual de `archive/zip` (sin zip-slip, con tope de
  entradas) y lo pasa a `ScanFS`; el endpoint `import-surface` acepta
  `archive_base64` y la UI sube el `.zip`. Tests verdes.
- [x] **UI** `web/` — `ImportSurfaceDialog`
  (`web/src/components/import-surface-dialog.tsx`) + `api.importSurface`
  (`web/src/lib/api.ts`), montado en la toolbar de la página de Assets. Subir o
  pegar un spec, elegir formato (auto/openapi/postman), y siembra activos vía
  `POST /api/assets/import-surface`. `tsc --noEmit` sin errores; biome limpio en
  los ficheros nuevos/tocados. Cap de 4 MiB en cliente.

## Checklist maestro
- [~] 1. Ingesta repo/OpenAPI/Postman — núcleo + tool de agente HECHOS; faltan server/UI/walker (`ingest/`, `agent/surface_ingest_tool.go` ✓; `server`, `web` pendientes)
- [ ] 2. Action + modo headless + `--diff-scope` + SARIF (`action.yml`, `cmd`, `report`)
- [ ] 3. Skill `autofix` gated + PR bajo aprobación (`skills/autofix`, `report`, `server`, `web`)
- [ ] 4. Router multi-proveedor + subscription login (`llmpool`, `llmpolicy`)
- [ ] 5. Mapeo compliance en reporte (`report/compliance`)
- [x] 6. Onboarding 5-min + demo target (`demo/`, `scripts/first-scan.sh`)
- [x] 7. Benchmark reproducible (`benchmarks/`, scoring por reviewer)
