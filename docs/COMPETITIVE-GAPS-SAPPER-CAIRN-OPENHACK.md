# Análisis competitivo: sapper-v2, Cairn y OpenHack vs ARTEX

Qué tienen estos tres proyectos que ARTEX **no** tiene hoy, y qué hacen
**mejor**. Basado en sus README/estructura públicos (dic-2026). Las cifras de
benchmark de cada proyecto son **autorreportadas** y no verificadas aquí.

- **sapper-v2** (`N1nEmAn/sapper-v2`) — "The Autonomous Pentest Legion": enjambre
  multi-agente para CTF/attack-defense, campeón del Tencent Attack-Defense CTF.
- **Cairn** (`oritera/Cairn`) — "AI state-space search engine": motor de
  búsqueda por grafo de hechos, pizarra/stigmergia, model-agnostic.
- **OpenHack** (`openhackai/OpenHack`) — "Open Source Pentest Harness": scanner
  local SAST + pentest con validación independiente y dashboard local.

> ⚠️ **Nota importante:** el README de sapper-v2 **compara explícitamente contra
> ARTEX**: afirma "14.72 puntos por delante de ARTEX (67.83)" en el "Baidu
> Agent+ live-fire range", dándose 82.55. No está verificado cómo se configuró
> la corrida de ARTEX ni si consentiste esa publicación. Conviene confirmarlo.

---

## 0. Resumen — matriz de capacidades

| Capacidad | sapper-v2 | Cairn | OpenHack | **ARTEX hoy** |
|---|:---:|:---:|:---:|:---:|
| Multi-agente | ✅ roles (commander/general/scout/soldier) | ✅ workers stateless + dispatcher | ✅ workers paralelos | ✅ planner/worker |
| Coordinación agente↔agente directa | ✅ (tmux "Language") | ❌ (pizarra) | ❌ | ❌ (grafo compartido) |
| Grafo de hechos/intents | ✅ (nvwabase) | ✅ (Fact/Intent/Hint) | ⚠️ interno | ✅ (exploration graph) |
| **Human-in-the-loop como dato inyectable** | ⚠️ | ✅ **Hints** | ⚠️ aprobaciones | ⚠️ aprobaciones (no "hint") |
| **Tiering de modelo por rol (coste)** | ✅ **élite/barato** | ⚠️ priority/task_types | ⚠️ por proveedor | ❌ |
| **Watchdog / auto-recuperación** | ✅ **relaunch+key-rotation** | ⚠️ dispatcher | ⚠️ checkpoints | ❌ |
| **Rotación de API keys (pool)** | ✅ `SAPPER_KEY_POOL` | ❌ | ❌ | ❌ |
| **Reciclaje por saturación de contexto + handover** | ✅ **playbook sucesor** | ⚠️ | ❌ | ❌ |
| **Login por suscripción (sin API key)** | ⚠️ vía CLI | ✅ Claude/Codex/Pi CLI | ✅ **Codex/Claude Code** | ❌ (diseño) |
| Breadth de proveedores LLM | ⚠️ varios | ⚠️ 3 CLIs | ✅ **~20** | ✅ router de alias |
| **Scan de código fuente (SAST) nativo** | ❌ | ❌ | ✅ **modo source** | ⚠️ sólo vía skill GSC |
| **Validación independiente del finding (2º agente + PoC ejecutado)** | ⚠️ | ⚠️ | ✅ **sí** | ⚠️ verificación, no 2º agente |
| **Cap de gasto en $ (spend limit)** | ⚠️ budget | ❌ | ✅ **$/tiempo + prices.json** | ⚠️ presupuesto tokens/turnos |
| CI con exit-code + `--fail-on` | ❌ | ❌ | ✅ | ✅ (gap #2) |
| **Binario standalone + instalador 1-línea** | ⚠️ tarball Docker | ❌ | ✅ **Bun 6 targets, firmado** | ❌ (sólo Docker) |
| **Marcador de atribución en el tráfico** | ⚠️ "taggant" propuesto | ❌ | ✅ **header `X-OpenHack-Engagement`** | ❌ |
| **Reanudar/checkpoint + triage que persiste entre scans** | ⚠️ handover | ⚠️ | ✅ **sí** | ⚠️ archive/restore |
| Scope/deny/confinamiento | ⚠️ `--goal` | ⚠️ caps | ✅ egress-proxy a in-scope | ✅ **fuerte** (foso) |
| Gobernanza/seguridad explícita | ⚠️ disclaimer | ⚠️ disclaimer | ✅ fuerte | ✅ **la más fuerte** |
| Reporte con evidencia | ⚠️ templates | ❌ | ✅ | ✅ **+ compliance** |
| General-purpose (más allá de pentest) | ⚠️ "Nüwa" | ✅ **math/VR/CTF** | ❌ | ❌ |

Leyenda: ✅ lo tiene de forma destacada · ⚠️ parcial/indirecto · ❌ no lo tiene.

---

## 1. sapper-v2 — lo que hace mejor

Diseñado para **ganar competencias CTF largas y desatendidas** (8h). Su fuerza es
la **orquestación de enjambre resiliente y barata**.

### 1.1 Coordinación directa entre agentes (no pizarra)
Los agentes se comunican **escribiendo en el panel tmux del otro** ("Language"),
no sólo leyendo un tablero compartido. El grafo de hechos es "historia
externalizada", no el canal de coordinación. Permite negociación/handoff en vivo
que una pizarra pura no da. **ARTEX coordina por grafo compartido**, sin canal
directo agente↔agente.

### 1.2 Tiering de modelo por rol = coste
"Elite brains decide, light brains mass-produce": commander/generals en un modelo
caro (GLM-5.3), soldiers/scouts en uno barato (DeepSeek Flash). Resultado
reportado: **mismos 85 flags con 1B tokens vs 4.5B del runner-up**. ARTEX tiene
cadena de perfiles LLM y rotación, pero **no asigna modelo por rol/tipo de tarea**
automáticamente.

### 1.3 Resiliencia de larga duración (lo más distintivo)
- **Watchdog** (script puro, sin LLM) que **relanza el commander caído con
  `--continue`**, rota keys y "cierra al sonar la bocina" (deadline).
- **Rotación automática de API keys** ante agotamiento de cuota (`SAPPER_KEY_POOL`).
- **Reciclaje por saturación de contexto** (~260K tokens medidos): el soldier
  agotado se reemplaza y **deja un playbook escrito a su sucesor**.
- El commander se escribe un **handover** y reanuda como su propio sucesor.

**ARTEX no tiene nada de esto**: ni auto-relaunch, ni key-pool, ni
recycling-con-handover. Para corridas autónomas largas es una brecha real.

### 1.4 Inteligencia de competencia emergente
- **Isomorphism transfer**: el commander detecta familias de retos
  estructuralmente idénticas y destila un playbook para los nuevos reclutas.
- **Signalman**: rol autoinventado que centraliza y envía flags.
- Plantillas de shellcode reutilizables, pipeline de pivot automático, cadenas
  multi-etapa que barren familias enteras.
- **Doctrina evolutiva**: 18 iteraciones, "cada post-mortem alimenta la próxima
  legislación" (SKILL.md de 426 líneas como doctrina).

### 1.5 Operativa
- Imagen ~1.2GB con **toolchain Kali completo + KB offline**.
- Agente y modelo **pluggables** (`--agent`, `--model`/`SAPPER_MODEL`).

---

## 2. Cairn — lo que hace mejor

Arquitectura **limpia y general**. Su fuerza es el **modelo mental** (búsqueda en
espacio de estados) y la **pizarra/stigmergia** minimalista.

### 2.1 Human-in-the-loop como primitiva de datos: **Hints**
Tres primitivas: **Fact** (hallazgo confirmado), **Intent** (exploración
planificada), **Hint** (juicio humano inyectado **en cualquier momento**, que los
agentes absorben en la siguiente lectura). El humano participa **sin pausar** la
ejecución. ARTEX tiene aprobaciones (gate), pero **no un canal de "pista" humana
continua** que el agente integre de forma asíncrona.

### 2.2 Workers stateless + dispatcher único escritor
- **Server** FastAPI mantiene sólo la consistencia del grafo.
- **Dispatcher** es el **único escritor** del protocolo (una sola fuente de
  verdad de escritura → menos condiciones de carrera).
- **Workers** reciben *sólo un prompt* y devuelven salida estructurada; sin estado.
- Bucle **OODA** y tres tipos de tarea generados en runtime desde el estado del
  grafo (**Bootstrap/Reason/Explore**), **sin roles predefinidos**.

Es un diseño más desacoplado que el planner/worker de ARTEX; el patrón
"dispatcher = único escritor" es una idea de robustez que ARTEX podría adoptar.

### 2.3 Model-agnostic por delegación a CLIs
No llama APIs de modelos: **orquesta CLIs de agentes** (Claude Code, Codex, Pi).
Cualquier endpoint que esos CLIs soporten funciona → incluye de facto **login por
suscripción** sin API key. ARTEX llama APIs directamente (más control, pero menos
"usa tu CLI ya logueado").

### 2.4 Modo local sin Docker
`runtime.execution: local`: los workers corren en el host con los CLIs ya
logueados, cada proyecto en su workspace aislado, **sin Docker ni keys en config**
(a costa de sandbox — el README lo advierte). Baja la barrera de arranque.

### 2.5 General-purpose
Explícitamente no define roles ni workflows; el mismo motor sirve para pentest,
**CTF, investigación de vulnerabilidades y pruebas matemáticas**. ARTEX es
pentest-específico.

### 2.6 Scheduling explícito
`max_workers`, `max_running_projects`, `max_project_workers`, `priority`,
`task_types`, timeouts por tarea con `conclude_timeout`. Palancas de concurrencia
claras y documentadas.

---

## 3. OpenHack — lo que hace mejor

El más **"producto"**: local-first, cuidado de supply-chain, y **doble modo
(SAST + pentest) con validación independiente**.

### 3.1 Scan de código fuente (SAST) nativo con validación
Modo **source**: mapea el codebase, hace pasadas de revisión enfocadas,
**desafía cada candidato** y **juzga la evidencia**; el finding confirmado trae un
PoC. Honra `.gitignore`/`.openhackignore`, salta symlinks y rutas de credenciales.
**ARTEX no tiene un modo SAST nativo** — depende de la skill `gsc-sast` (GSC MCP
externo). Un scanner de fuente propio sería una gran adición.

### 3.2 Validación independiente del finding (doble agente + PoC ejecutado)
- Source: cada candidato se **desafía** antes de confirmarse.
- Pentest: cada finding se **reproduce con un agente separado** que **escribe y
  ejecuta un PoC**. El README es explícito: un hallazgo de source **no** es prueba
  de explotabilidad en runtime.
ARTEX tiene verificación + "evidence-backed vs reported", pero **no un segundo
agente independiente que re-pruebe** el hallazgo. Subiría mucho la confianza/FP.

### 3.3 Control de coste en dinero
**Spend limit ($50 por defecto)** y **time limit** por corrida, lo que ocurra
primero; `prices.json` por modelo; modelos sin precio conocido usan sólo tiempo.
ARTEX acota por **tokens/turnos**, no por **dinero** — un cap en $ es más legible
para un operador.

### 3.4 Breadth de proveedores + login por suscripción (real)
~20 proveedores (OpenAI, Anthropic, OpenRouter, Gemini, Groq, DeepSeek, Mistral,
xAI, Together, Fireworks, Cerebras, … + endpoint OpenAI-compat). **Dos vía
suscripción CLI** (Codex, Claude Code) **con sus herramientas deshabilitadas y sin
copiar los tokens de login**. ARTEX hizo el **router de alias** (gap #4) pero el
**login por suscripción quedó como diseño** — OpenHack muestra cómo hacerlo seguro.

### 3.5 Scope con marcador de atribución
El egress del sandbox sale **sólo por un proxy** limitado a hosts in-scope, y cada
request lleva `X-OpenHack-Engagement: <id>` para que **el dueño del target pueda
identificar y bloquear** el tráfico. ARTEX confina egress por proxy pero **no
emite un marcador identificable** — añadirlo sería un gesto de higiene defensiva.

### 3.6 Reanudar / checkpoint / triage persistente
Scans **reanudables y con checkpoint**; el **triage se arrastra entre scans** del
mismo proyecto; los parciales se marcan como parciales ("no significa que esté
limpio"). ARTEX tiene archive/restore de tareas, no **resume con triage heredado**.

### 3.7 Distribución y supply-chain
- **Binarios standalone (Bun) para 6 targets**, instalador de una línea
  (`curl … | sh`), sin sudo, sin tocar el perfil de shell.
- **SHA-256 + firma + notarización macOS**, versión de Bun pinneada,
  `--frozen-lockfile`, verificación de updates por firma (y rechazo durante un
  scan activo). ARTEX se distribuye **sólo por Docker/GHCR** — un binario único
  bajaría muchísimo el time-to-first-run para la cara CLI.

### 3.8 Data-minimization honesta
Dashboard sólo en loopback, **sin cuenta**, telemetría mínima y **documentada al
detalle** (qué se envía y qué no), opt-out por env. Almacenamiento de claves en
claro **declarado abiertamente**. Es una postura de privacidad que ARTEX comparte
en espíritu (privacy gateway) pero **documenta menos** para el usuario final.

### 3.9 UX de hallazgo→fix
"**Copy for agent**" entrega un finding a un coding-agent; `--json` + exit-codes
para CI; dashboard con Assistant conversacional. Buen pulido de producto.

---

## 4. Brechas de ARTEX consolidadas (qué incorporar)

Ordenadas por impacto, respetando el **foso de gobernanza** de ARTEX (nada
auto-scopea, texto inerte, confinamiento, HITL).

### 🥇 Alta prioridad
1. **Resiliencia de corrida larga** (de sapper): watchdog que reanuda una tarea
   caída, **rotación de pool de API keys** ante 429/quota, y **reciclaje por
   saturación de contexto con handover escrito**. Es lo que separa "demo" de
   "8h desatendido".
2. **Tiering de modelo por rol/tarea** (de sapper): planner en modelo fuerte,
   workers de volumen en modelo barato — automático, no manual. ARTEX ya tiene
   cadena de perfiles; falta la **política de asignación por rol**.
3. **Scan de código fuente (SAST) nativo con validación** (de OpenHack): modo
   source propio (map → pasadas → desafío → juicio → PoC), honrando ignores.
   Hoy ARTEX depende de GSC externo.
4. **Validación independiente del finding por 2º agente** (de OpenHack): re-probar
   cada finding confirmado con un agente/sandbox separado antes de reportarlo.
   Reduce FP y sube la barra de evidencia.

### 🥈 Media
5. **Login por suscripción** (de OpenHack/Cairn): terminar el gap #4 con el
   patrón seguro de OpenHack (CLI en dir temporal, tools deshabilitadas, sin
   copiar tokens).
6. **Cap de gasto en $** (de OpenHack): además de tokens/turnos, un límite en
   dinero con tabla de precios por modelo.
7. **"Hints" — canal humano asíncrono** (de Cairn): inyectar juicio humano que el
   agente absorbe sin pausar, no sólo gate de aprobación.
8. **Resume con triage heredado** (de OpenHack): reanudar una evaluación y
   arrastrar el triage previo entre corridas.

### 🥉 Baja / higiene
9. **Marcador de atribución en el egress** (de OpenHack): header
   `X-ARTEX-Engagement: <task-id>` para que el defensor identifique/bloquee.
10. **Binario standalone + instalador 1-línea** (de OpenHack) para la cara CLI,
    con checksums/firma — complementa el `run.sh`/Docker actual.
11. **Dispatcher como único escritor del grafo** (de Cairn): endurecer la
    consistencia de escritura del exploration graph.
12. **Modo local sin Docker** (de Cairn) para arranque instantáneo en laptop del
    pentester (con la advertencia de sandbox).
13. **Coordinación agente↔agente** (de sapper): canal directo acotado para
    handoff, manteniendo el grafo como historia auditable.

---

## 5. Lo que ARTEX ya hace mejor (para contexto honesto)

No todo es brecha — ARTEX lidera en varias áreas frente a los tres:

- **Gobernanza/foso**: scope/deny, intercept/guard HITL, confinamiento de ficheros
  (`os.Root`+drop de privilegios), budgets, **MCP risk-gating (allow/ask/deny)**,
  **privacy gateway** que enmascara IPs al proveedor. Ninguno de los tres tiene
  este nivel.
- **Doble grafo**: asset graph + exploration graph (los otros tienen uno).
- **Evidencia por MITM proxy** atada a cada finding.
- **Librería de skills multi-dominio gated** (AD, K8s, cloud, CI/CD, IoT, DB).
- **Reporte con mapeo de compliance** (OWASP/CWE/SOC2/ISO27001/PCI) — ninguno lo tiene.
- **ARTEX como gate de PR** con SARIF + diff-scope + fail-on.
- **Ingesta directa** OpenAPI/Postman/repo-zip → asset graph.

sapper es más fuerte en **orquestación de enjambre y resiliencia**; Cairn en
**elegancia arquitectónica y generalidad**; OpenHack en **producto local, SAST y
supply-chain**. ARTEX en **gobernanza, evidencia y cobertura empresarial**.

---

## 6. Recomendación

Las cuatro de 🥇 (resiliencia, tiering, SAST nativo, validación por 2º agente) son
las que más acortan distancia con el estado del arte sin tocar el foso. Sugiero
priorizar **resiliencia de corrida larga** (impacto inmediato en autonomía real) y
**SAST nativo + validación por 2º agente** (sube calidad/credibilidad de
hallazgos). El resto son incrementos de higiene y UX.

> Sobre la cifra de sapper (ARTEX 67.83): antes de darla por buena, reproducir la
> corrida con configuración conocida de ARTEX; una comparación publicada por un
> competidor con setup opaco no es una medición válida de ARTEX.
