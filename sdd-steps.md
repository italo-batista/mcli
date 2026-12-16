

Abaixo está o **pacote completo e definitivo de comandos do GitHub Spec Kit** já fechado com todas as suas decisões (**Opção A — sessão interativa**, **Go no CLI**, **registro remoto**, **consulta ativa ao CLI alvo**, **cold-start público + personalização local**, **1 modelo `default` na v1** e gancho para v2/v3).

---

## Passo 0 — Inicializar o projeto no terminal (already done)

```bash
uv tool install specify-cli
specify init cli-assistant --ai <seu-agente>   # ex.: claude, copilot, cursor-agent, gemini
cd mcli
```

*MCLI stands for Magical CLI ou MyCLI, whatever the user likes more.*

---

## Passo 1 — `/speckit.constitution`

There is already a constitution. Combine both.

Cole no chat do agente logo após inicializar o repositório:

```text
/speckit.constitution
Crie a constituição do projeto com os seguintes princípios inegociáveis:

1. Zero LLM e Execução 100% Local/Gratuita:
   - É proibido depender de APIs de LLM, chaves externas pagas ou inferência generativa em runtime.
   - Toda recomendação e autocomplete em produção deve rodar localmente dentro do binário Go usando Recuperação da Informação (IR), modelos estatísticos/preditivos leves e parsing estruturado das CLIs locais.

2. Binário Único em Go e Distribuição via Homebrew:
   - O CLI em produção deve compilar como um binário estático único em Go (sem exigir Python, Node ou runtime externo na máquina do usuário), pronto para distribuição via Homebrew Tap e releases no GitHub.
   - Scripts de mineração de dados públicos, treinamento offline e futuro benchmarking podem residir em diretório separado (ex.: `training/`), gerando artefatos portáveis (ex.: JSON versionado) consumidos nativamente pelo binário Go.

3. Arquitetura Orientada a Interfaces e Módulos:
   - O núcleo do CLI não pode conter lógica hardcoded de ferramentas específicas nem de um algoritmo único de recomendação.
   - Contratos obrigatórios:
     * `CLIPlugin`: define catálogo de comandos, sondas de descoberta de entidades e extratores de contexto/erro.
     * `RecommenderStrategy`: interface única de recomendação; na v1 existe apenas a implementação `default`, mas todo o CLI deve interagir apenas via interface para permitir novos modelos e troca por configuração persistente na v2+.
     * `MetricsProvider`: interface opcional reservada nos plugins para a futura funcionalidade de gráficos de recursos no terminal.

4. Segurança no Registro Remoto e Privacidade Local:
   - Plugins baixados do registro remoto devem ser declarativos (manifesto + catálogo + sondas + pesos pré-treinados), sem execução de código remoto arbitrário, e validados por checksum SHA-256 e compatibilidade semver antes da ativação.
   - O histórico local usado para personalização nunca sai da máquina do usuário e deve sanitizar padrões comuns de segredos/tokens antes de persistir.

5. Responsividade e Segurança Operacional:
   - O autocomplete na sessão interativa não pode bloquear esperando chamadas externas a `docker`/`kubectl`; consultas de entidades usam cache local com TTL curto, timeout estrito e atualização assíncrona.
   - Nenhuma sugestão é executada automaticamente sem confirmação explícita do usuário.
```

---

## Passo 2 — `/speckit.specify` (Escopo da v1)

```text
/speckit.specify
Especificar a v1 do produto: uma ferramenta CLI em Go, instalável via Homebrew, que oferece uma sessão interativa própria (REPL/TUI estilo `claude`) para facilitar o uso de outras CLIs (como `docker` e `kubectl`) por meio de autocomplete contextual e sugestão de próximo comando sem uso de LLM.

Jornadas e requisitos funcionais da v1:

1. Gerenciamento e Setup Inicial (`init` e subcomandos):
   - Após instalar via Homebrew, o usuário roda `init` e seleciona quais CLIs deseja assistência (ex.: `docker`).
   - O CLI conecta-se ao registro remoto, baixa e valida os pacotes dos plugins escolhidos e passa a recomendar apenas as ferramentas ativas.
   - O usuário pode gerenciar plugins a qualquer momento via subcomandos: `add plugin <nome>` (ex.: `add plugin kubectl`), `list plugins` (instalados e disponíveis no registro remoto), `update plugins` e `remove plugin <nome>`.

2. Sessão Interativa (Opção A):
   - Ao executar o binário sem subcomando administrativo (ou via comando `shell`), o usuário entra na sessão interativa do CLI.
   - Dentro da sessão, o usuário digita e executa comandos das ferramentas suportadas (ex.: `docker ps`, `kubectl get pods`), visualiza a saída normalmente no terminal e recebe:
     a) Sugestão proativa de próximo comando logo após a execução anterior (ex.: após `docker ps`, sugerir `docker logs <container>`; após `kubectl get pods` com pod em erro, sugerir `kubectl logs <pod-com-falha> -n <namespace>`).
     b) Autocomplete contextual em tempo real enquanto digita (subcomandos, flags e nomes reais de entidades).

3. Consulta Ativa de Entidades nas CLIs Alvo:
   - Cada plugin sabe consultar diretamente sua CLI instalada (ex.: `docker ps --format json`, `docker images`, `kubectl get pods -o json`, `kubectl get namespaces -o json`, contexto/namespace ativo) para manter atualizados os nomes de containers, imagens, pods, namespaces e status de falha.
   - A consulta respeita timeout curto, armazena em cache de curta duração e atualiza em segundo plano após comandos ou expiração de TTL, degradando graciosamente se o daemon Docker ou cluster Kubernetes estiver inacessível.

4. Modelo de Recomendação `default` (Cold-start + Personalização Local):
   - Na v1 haverá exatamente 1 modelo disponível, configurado como `default`.
   - O modelo inicia com conhecimento prévio de transições comuns derivado de datasets/históricos públicos de comandos (embarcado no pacote do plugin baixado do registro remoto).
   - Conforme o usuário executa comandos na sessão, o modelo atualiza localmente as frequências e transições do usuário para personalizar o ranqueamento ao fluxo real de trabalho dele.

5. Configuração Persistente:
   - O usuário pode consultar e alterar configurações persistentes via subcomandos (ex.: `config get` / `config set`), incluindo `recommender.model` (fixado em `default` na v1, já pronto para múltiplos modelos nas próximas versões), URL do registro remoto e TTL de cache de entidades.

Critérios de aceite principais:
- Instalar apenas `docker` no `init` garante que comandos de `kubectl` não aparecem nas sugestões até o usuário executar `add plugin kubectl`.
- `add plugin kubectl` baixa o plugin do registro remoto, valida o checksum e habilita imediatamente sugestões de Kubernetes.
- Quando houver um pod em estado de falha (`Error`, `CrashLoopBackOff`, `ImagePullBackOff`, etc.) no namespace ativo, a recomendação após listagem ou erro prioriza `kubectl logs` / `kubectl describe` preenchido com o pod falho real.
- Configurações alteradas persistem entre sessões.
```

---

## Passo 3 — `/speckit.clarify` (Ajustes finos de UX antes da arquitetura)

Como já resolvemos os 5 pontos principais, rode `/speckit.clarify` focado apenas nos **detalhes finos de UX e borda** da Opção A + Registro Remoto:

```text
/speckit.clarify
Analise a especificação da v1 e esclareça apenas lacunas remanescentes de UX e casos de borda, especialmente:
1. Como o usuário seleciona/aceita uma sugestão dentro da sessão interativa (ex.: `Tab` para aceitar ghost text, setas ↑/↓ em lista dropdown ou atalho numérico).
2. Comportamento quando o usuário digita um comando de shell comum (ex.: `ls`, `cd`, `clear`, `exit`) ou de uma CLI cujo plugin não está instalado dentro da sessão interativa (passthrough transparente vs bloqueio).
3. Estratégia de fallback offline quando `add plugin` é chamado sem internet ou quando o binário alvo (`docker` / `kubectl`) não está instalado localmente.
4. Como o modelo lida com comandos interativos de longa duração dentro da sessão (ex.: `docker logs -f`, `docker exec -it`, `kubectl port-forward`).
```

*(Dica de PM: preste atenção especial ao **item 4** — `docker exec -it` e `kubectl logs -f` precisam de alocação de TTY/passthrough limpo em Go para não quebrar o terminal interativo!)*

---

## Passo 4 — `/speckit.plan` (Arquitetura Go + Pipeline de Dados Offline)

```text
/speckit.plan
Gere o plano técnico em Go respeitando a constituição:

1. Estrutura de pacotes do binário Go:
   - `cmd/`: CLI de entrada com `spf13/cobra` (`init`, `shell` / comando raiz interativo, `add plugin`, `list plugins`, `remove plugin`, `update plugins`, `config`).
   - `internal/shell/`: sessão interativa (REPL com autocomplete em tempo real + painel/lista de sugestões e passthrough TTY adequado para comandos interativos como `exec -it` e `logs -f`).
   - `internal/core/`: interfaces `CLIPlugin`, `EntityProbe`, `RecommenderStrategy`, `MetricsProvider` (reservada para v3) e `SessionContext` (último comando, exit code, diretório, namespace/contexto ativo, entidades em cache).
   - `internal/registry/`: cliente HTTP do registro remoto de plugins, verificação SHA-256, validação de `plugin_api_version` e armazenamento local em `~/.config/<app>/plugins/` (ou XDG equivalente).
   - `internal/entities/`: gerenciador concorrente (goroutines + `context.WithTimeout`) de sondas de entidades com cache em memória + TTL curto e fallback gracioso.
   - `internal/recommender/`:
     * Implementação `default` da v1 em Go puro: modelo híbrido leve combinando transições Markovianas contextuais (pré-carregadas de priors públicos + atualizadas com histórico local sanitizado), score lexical BM25/TF-IDF sobre prefixo/descrição e bônus determinístico para entidades com estado de falha (ex.: pod com erro -> `logs`/`describe`).
     * Persistência local do histórico/contadores do usuário (SQLite embarcado sem CGO ou JSON/BoltDB leve) com sanitização de segredos.
   - `internal/config/`: leitura/escrita de configuração persistente (`config.yaml` / `config.json`), incluindo `recommender.model: default`.

2. Estrutura de Plugin Declarativo (baixado do registro remoto):
   - Manifesto versionado (YAML/JSON) contendo: metadados do plugin, catálogo de comandos/subcomandos/flags com descrições, definição de sondas de entidades (comando CLI + parser JSONPath/regex + TTL), regras de detecção de falha (ex.: status `CrashLoopBackOff`, `Exited (1)`) e tabela inicial de transições/priors treinada em dados públicos.
   - Definir também um repositório/diretório `registry-seed/` no projeto para os primeiros plugins (`docker` e `kubectl`) e documentação do formato de publicação no registro remoto (ex.: GitHub Releases / índice JSON).

3. Pipeline offline de dados públicos (`training/`):
   - Scripts reprodutíveis (em Python) para coletar/curar sequências públicas de comandos Docker e Kubernetes, calcular as probabilidades/priors iniciais e exportar os artefatos JSON embarcados nos pacotes dos plugins.

4. Empacotamento e Distribuição:
   - Configuração de build multiplataforma (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`) com GoReleaser e template de Fórmula Homebrew.
```

---

## Passo 5 — Validação, Quebra em Tarefas e Implementação

Rode nesta ordem após aprovar o `plan.md`:

```text
/speckit.checklist
Gere checklists de validação verificando: (1) ausência total de chamadas a LLMs, (2) desacoplamento via interfaces `CLIPlugin`, `RecommenderStrategy` e `MetricsProvider`, (3) integridade/segurança do download remoto de plugins, (4) suporte a comandos TTY interativos na sessão, e (5) cenários de falha no Docker e Kubernetes.
```

```text
/speckit.tasks
Divida o plano em tarefas incrementais testáveis:
1. Contratos centrais (`core`), configuração persistente e armazenamento local sanitizado.
2. Registro remoto declarativo + validação SHA-256 + pacotes seed `docker` e `kubectl` + script offline de priors públicos.
3. Engine de descoberta de entidades com cache TTL + timeout + tratamento de erro offline.
4. Implementação do modelo `default` (`RecommenderStrategy`) com cold-start + adaptação local.
5. Sessão interativa (autocomplete em tempo real + sugestão pós-comando + passthrough TTY).
6. Subcomandos (`init`, `add plugin`, `config`) + testes de integração e setup de GoReleaser/Homebrew.
```

```text
/speckit.analyze
Valide consistência entre constitution, spec.md, plan.md e tasks.md, checando se todos os requisitos (Homebrew, registro remoto, consulta às CLIs, modelo único na v1 extensível para v2, e contrato reservado para gráficos da v3) estão cobertos sem lacunas.
```

```text
/speckit.implement
Execute as tarefas em ordem, criando testes unitários para os parsers de entidades (`docker ps`, `kubectl get pods` com falha), registro remoto (mock HTTP + checksum), modelo `default` e configuração persistente.
```

---

## Passo 6 — O que você vai rodar depois (v2 e v3)

Quando a v1 estiver funcionando e instalada no seu Mac via `brew`:

- **Ciclo `002-multi-model-benchmark` (`/speckit.specify`)**:
  > *"Adicionar novos modelos locais gratuitos ao `RecommenderStrategy` (ex.: BM25 puro, Ranker tabular/GBDT exportado do treino offline em Python via JSON/árvores, e N-gram estendido), permitir ao usuário trocar o modelo via `config set recommender.model <nome>`, e criar uma suíte reproduzível de benchmark (Hit@1, Hit@3, Hit@5, MRR, latência p95 e uso de memória) para comparar os modelos e validar qual deve ser o `default`."*

- **Ciclo `003-shell-resource-charts` (`/speckit.specify`)**:
  > *"Implementar a visualização de gráficos de uso de recursos dentro da sessão interativa consumindo o contrato `MetricsProvider` dos plugins: contagem de pods ativos/pendentes/com falha por namespace ou todos os namespaces, e gráficos de uso/reserva de memória e CPU em terminal (Unicode/ANSI)."*

---