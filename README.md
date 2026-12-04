# meu-harness

Harness de agente de IA escrito do zero em Go, falando direto com a API do Gemini.
É um projeto de estudo: cada etapa do roadmap abaixo vira código aqui dentro.

## Rodar

```powershell
Copy-Item .env.example .env   # e preencha GEMINI_API_KEY
go run ./cmd/harness
```

Comandos no prompt: `/limpar` zera o histórico, `/sair` encerra.

## Estrutura

```
cmd/harness/      REPL (entrada do usuário, impressão em streaming)
internal/llm/     tipos neutros (Message, ToolCall...) + adaptador do Gemini
internal/agent/   loop agêntico: modelo → ferramentas → modelo
internal/tools/   registro de ferramentas + buscar_clima (Open-Meteo)
```

O harness é dono do histórico: o `Model` é sem estado e recebe a conversa
inteira a cada chamada. É isso que permite injetar resultados de ferramentas,
compactar contexto e trocar de provedor sem reescrever o resto.

---

# Roadmap de estudos

Cada fase tem **conceitos** para estudar e uma **entrega** no harness.
A ordem importa: cada fase usa o que a anterior construiu.

### Fase 0 — Fundamentos de LLM ✅
**Conceitos:** tokens e tokenização · janela de contexto · temperatura e sampling ·
system prompt vs. mensagens · papéis (`user`/`model`) · streaming · custo por token.

**Entrega:**
- [x] SDK do Gemini + chat em streaming
- [x] Interface `Model` independente de provedor
- [x] Contagem de tokens por resposta

### Fase 1 — Tools (function calling)
**Conceitos:** declaração de função com JSON Schema · o modelo *pede* a chamada e o
harness *executa* · resultado da ferramenta volta como mensagem · chamadas em paralelo ·
erros de ferramenta como informação para o modelo (não como crash) · descrições de
ferramenta são prompt.

**Entrega:**
- [x] Tipos `ToolCall` / `ToolResult` em `internal/llm`
- [x] Registro de ferramentas (`internal/tools`)
- [x] Ferramenta `buscar_clima` (Open-Meteo, sem chave)
- [ ] Ferramentas: `ler_arquivo`, `escrever_arquivo`, `listar_diretorio`, `buscar`, `shell`

### Fase 2 — O loop agêntico
**Conceitos:** loop *modelo → ferramenta → modelo* até o modelo parar de pedir
ferramentas · condição de parada · limite de iterações (orçamento) · detecção de loop
(mesma chamada repetida) · ReAct (raciocinar + agir) · planejamento e listas de tarefas.

**Entrega:**
- [x] `internal/agent` com o loop
- [x] Limite de passos por turno (falta: limite de tokens)
- [ ] Guarda contra loops repetitivos
- [ ] Log/transcript de cada execução em JSONL

### Fase 3 — Permissões e hooks
**Conceitos:** ações reversíveis vs. irreversíveis · aprovação humana (human-in-the-loop) ·
allowlist/denylist · sandbox de diretório (path traversal) · hooks *antes/depois* de cada
ferramenta · prompt injection vinda de resultados de ferramenta.

**Entrega:**
- [ ] Modos: `perguntar`, `auto-leitura`, `auto-tudo`
- [ ] Sandbox: ferramentas só enxergam o diretório de trabalho
- [ ] Hooks configuráveis (`pre_tool`, `post_tool`)

### Fase 4 — Contexto e memória
**Conceitos:** a janela enche — e aí? · truncamento vs. sumarização (compactação) ·
prompt/context caching · memória de curto prazo (conversa) vs. longo prazo (arquivos) ·
o que vale a pena lembrar.

**Entrega:**
- [ ] Compactação automática ao passar de X% da janela
- [ ] Memória persistente em arquivos entre sessões
- [ ] Arquivo de instruções do projeto (estilo `AGENTS.md`) carregado no system prompt

### Fase 5 — RAG (Retrieval-Augmented Generation)
**Conceitos:** embeddings · similaridade de cosseno · chunking · banco vetorial ·
busca híbrida (vetor + palavra-chave) · re-ranking · RAG como *ferramenta* vs. RAG
injetado no prompt.

**Entrega:**
- [ ] Indexar uma pasta de documentos com embeddings do Gemini
- [ ] Ferramenta `buscar_documentos`
- [ ] Comparar: busca por palavra-chave vs. vetorial

### Fase 6 — Evals
**Conceitos:** "se não mede, não melhora" · casos de teste com tarefa + verificação ·
verificadores determinísticos (o arquivo existe? o teste passa?) vs. LLM-as-judge ·
taxa de sucesso, custo e nº de passos · regressão ao mudar prompt/modelo ·
variância (rodar N vezes).

**Entrega:**
- [ ] `cmd/eval` que roda uma suíte de tarefas em diretórios temporários
- [ ] Relatório: sucesso, tokens, passos, tempo
- [ ] Comparar dois modelos / dois system prompts lado a lado

### Fase 7 — MCP (Model Context Protocol)
**Conceitos:** protocolo aberto para expor ferramentas/recursos a qualquer agente ·
cliente vs. servidor · transportes (stdio, HTTP) · `tools/list`, `tools/call`,
resources, prompts · JSON-RPC 2.0.

**Entrega:**
- [ ] Harness como **cliente** MCP: carregar ferramentas de servidores externos
- [ ] Expor as ferramentas do harness como **servidor** MCP
- [ ] Configuração de servidores em arquivo

### Fase 8 — Subagentes e multi-agente
**Conceitos:** delegar subtarefas com contexto limpo · orquestrador/trabalhador ·
execução em paralelo · comunicação entre agentes · quando multi-agente *não* vale o custo.

**Entrega:**
- [ ] Ferramenta `delegar` que cria um subagente com ferramentas restritas
- [ ] Subagentes em paralelo com goroutines
- [ ] Eval comparando agente único vs. orquestrador

### Fase 9 — Fine-tuning
**Conceitos:** quando fazer fine-tuning vs. prompt engineering vs. RAG · SFT (supervised
fine-tuning) · LoRA / PEFT · preparar dataset (formato, qualidade > quantidade) ·
destilação (modelo grande ensina o pequeno) · overfitting · avaliar antes/depois com a
suíte da Fase 6.

**Entrega:**
- [ ] Exportar transcripts bem-sucedidos (Fase 2) como dataset de treino
- [ ] Fine-tuning de um modelo pequeno (ex.: Gemma via LoRA)
- [ ] Rodar as evals no modelo base vs. ajustado

### Fase 10 — Produção
**Conceitos:** observabilidade (traces de cada passo) · retries e backoff · rate limits ·
controle de custo · múltiplos provedores e fallback · segurança e segredos.

**Entrega:**
- [ ] Segundo provedor implementando `Model` (ex.: Claude ou um modelo local via Ollama)
- [ ] Retry com backoff exponencial
- [ ] Dashboard simples de custo e traces

---

## Referências

- [Gemini API — docs](https://ai.google.dev/gemini-api/docs)
- [Gemini — function calling](https://ai.google.dev/gemini-api/docs/function-calling)
- [Anthropic — Building effective agents](https://www.anthropic.com/engineering/building-effective-agents)
- [Model Context Protocol](https://modelcontextprotocol.io)
- [ReAct: Synergizing Reasoning and Acting in Language Models](https://arxiv.org/abs/2210.03629)
- [LoRA: Low-Rank Adaptation of Large Language Models](https://arxiv.org/abs/2106.09685)
