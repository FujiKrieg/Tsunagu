# Registro cronológico de execução — Moku + Tsunagu

**Finalidade:** manter um histórico verificável das investigações, decisões, alterações, comandos, testes, falhas, commits e artefatos produzidos durante o desenvolvimento dos forks.

**Regra:** este arquivo é append-only. Adicione novas entradas em ordem cronológica; não apague nem reescreva registros antigos. Para corrigir um registro, adicione uma retificação com data e referência à entrada original. A cópia deste arquivo em Moku e Tsunagu deve permanecer byte a byte idêntica.

## Como registrar o trabalho

Cada atividade relevante deve ter um identificador e registrar, conforme aplicável:

1. **Objetivo e origem:** solicitação do usuário, requisito/feedback relacionado e o que se pretende verificar ou alterar.
2. **Estado inicial:** data, repositório, branch, SHA inicial, PR/workflow relacionado e arquivos/documentos consultados. Não presumir que um estado antigo ainda está vigente.
3. **Decisões e autorização:** decisões do usuário, opções consideradas, escolha adotada, justificativa, limites aprovados e itens que continuam sem autorização. Distinguir decisão do usuário de recomendação técnica.
4. **Investigação:** caminhos, símbolos/funções, commits, logs e evidências examinados; registrar achados confirmados, hipóteses e pontos desconhecidos separadamente.
5. **Execução:** cada alteração por arquivo/caminho, motivo e resultado. Registrar comandos/scripts completos, diretório de trabalho, parâmetros importantes, entradas/saídas e código de saída. Para extrações, cópias ou arquivos gerados, anotar origem e destino exatos.
6. **Verificação:** testes e cenários exatos, SHA testado, resultado por etapa, avisos, falhas e testes que não foram executados. Para CI, incluir workflow, run ID/link, jobs e SHA do commit testado.
7. **Artefatos:** nome/caminho, versão, workflow/run, SHAs dos repositórios de origem e SHA-256. A política de versão do Setup continua em `docs/BUILD_VERSIONING_POLICY.md`.
8. **Fechamento:** estado real (investigado, implementado, compilado, testado, validado visual/funcionalmente ou aceito pelo usuário), limitações, riscos, bloqueios e próxima ação concreta.

Registre também tentativas malsucedidas, erros e rollbacks relevantes. Não transforme CI verde em aceite visual/funcional. Não afirme que algo foi corrigido sem evidência correspondente. Não registre tokens, senhas, chaves privadas, cookies ou outros segredos; remova-os dos comandos e logs.

## Qual documento deve receber cada informação

- **Este registro:** sequência cronológica do que aconteceu, quando, em qual SHA e com quais evidências.
- **`CURRENT_HANDOFF.md`:** fotografia atual do trabalho ativo, bloqueios e próximos passos. Não precisa repetir o diário completo.
- **`PROJECT_CONTEXT.md`:** regras e contexto técnico duradouros.
- **`USER_FEEDBACK_AND_REMEDIATION_PLAN.md`:** solicitações, requisitos, preferências, problemas relatados e critérios de aceite do usuário.
- **`PROJECT_READINESS_MATRIX.md`:** situação por área, gates, prioridade e evidência de prontidão.
- **ADRs:** decisões arquiteturais duradouras e suas consequências.
- **`docs/BUILD_VERSIONING_POLICY.md`:** identificação e histórico dos Setups.

Quando o usuário tomar uma decisão relacionada ao projeto, registre-a com data, sentido fiel e efeito prático tanto neste histórico quanto no documento especializado correspondente. Não trate silêncio como aprovação nem hipótese como decisão.

Não crie automaticamente um arquivo separado `ACTIVE_WORK.md` ou `TODO_NOW.md` para repetir o handoff. Um plano técnico próprio só deve virar documento separado quando tiver escopo duradouro, critérios específicos e responsabilidade que não caibam nos documentos existentes; nesse caso, atualize o índice canônico.

---

## Entradas

### DOC-2026-12-30-001 — Política de documentação e rastreabilidade

**Data:** 30/12/2026  
**Tipo:** decisão de organização documental e atualização do prompt de continuidade  
**Solicitação:** o usuário pediu que o prompt mestre deixasse explícito que toda atividade e toda decisão do usuário devem ser documentadas; pediu também que perguntas futuras sejam respondidas primeiro pela documentação e, se ela não bastar, pela inspeção do código e das evidências. Perguntou se deveria existir um Markdown separado para tarefas imediatas.

**Estado inicial conferido**
- Moku, branch `work/windows-desktop`: `0ff48dde4023e4262ab6d8fbc8fbea5f020234c9`.
- Tsunagu, branch `work/windows-desktop`: `1393070b6ea3a9e914ff572f48f3dbd6f49cbdf7`.
- Branches `experiment/upstream-0.17` foram localizadas nos dois forks; esta atividade não as alterou.
- `DOCUMENTATION_INDEX.md` Moku consultado (blob inicial `98277d9fddc2d490ccdfc79b1ee3961b12cbf113`).
- Prompt mestre consultado (blob inicial `78f5775c4248f8f2b3445239f29a61d011fdc3fe`).
- `CURRENT_HANDOFF.md` consultado para confirmar sua função de resumo de estado e próximos passos.

**Decisão de organização adotada nesta atualização**
- Não criar `ACTIVE_WORK.md` nem `TODO_NOW.md`: o handoff já é o lugar do bloco ativo, bloqueios e próximos passos; a matriz mantém prioridades e critérios. Um segundo arquivo com a mesma função criaria fontes concorrentes.
- Criar este `docs/EXECUTION_LOG.md` como histórico cronológico append-only, que registra ações e decisões sem substituir os documentos especializados.
- Manter este arquivo byte a byte idêntico em Moku e Tsunagu.

**Alterações documentais**
- Atualizado `docs/MASTER_CONTINUITY_PROMPT_MOKU_TSUNAGU.md` para exigir registro de investigações, comandos, alterações, decisões, testes, falhas, rollbacks, SHAs, workflows e artefatos; explicitar o papel de cada documento; orientar perguntas futuras a começarem pela documentação e avançarem ao código/testes quando necessário; e impedir arquivos paralelos de tarefas imediatas sem necessidade.
  - Commit resultante da atualização do prompt em Moku: `ba8ea3deb6f8986cb567ffbc4f531e7c2dc4919b`.
- Atualizado `DOCUMENTATION_INDEX.md` Moku para catalogar o registro de execução nos dois repositórios, explicar sua função e atualizar as contagens esperadas.
  - Commit resultante da atualização do índice em Moku: `52a09c17e783cbbfed5f6c1afb8f9a2abf4f0058`.
- Criado este arquivo nos dois forks. Os SHAs dos commits de criação são informados no retorno desta atividade e podem ser conferidos no histórico GitHub; este arquivo não tenta conter o SHA do próprio commit que o cria.

**Escopo e segurança**
- Atividade somente documental.
- Nenhum código funcional, branch upstream, `main`, PR, banco de dados, backup, AppData, extensão de terceiros ou Setup foi alterado ou gerado.
- Nenhum teste de runtime ou build foi executado; a validação desta tarefa é documental e de consistência entre as cópias.

**Próxima ação**
- Confirmar que as duas cópias de `docs/EXECUTION_LOG.md` são byte a byte idênticas, que o índice lista o novo arquivo e que os heads das branches estáveis apontam para os commits documentais esperados.

### DOC-2026-12-30-002 — Aceitação manual seletiva do Moku upstream 0.17

**Data:** 30/12/2026  
**Tipo:** feedback de teste manual do usuário e direção de integração seletiva.

**Origem e evidência**
- O usuário testou a versão original/upstream do Moku 0.17: fontes e filtro Language, idiomas de extensões, Biblioteca, adição da mesma obra por outra variante, capítulos alternativos, progresso, página de detalhes e Popular Right Now.
- O usuário confirmou explicitamente que a mesma obra da mesma extensão, salva por outra variante de idioma, aparece como uma entrada separada na Biblioteca.
- O registro integral, limites da evidência e critérios de aceite estão em docs/UPSTREAM_017_USER_ACCEPTANCE_2026-12-30.md, criado em ambos os forks com conteúdo idêntico.
- Esta é uma observação manual relatada pelo usuário. Não foi feita auditoria independente do código upstream nesta entrada e não se afirma que todas as extensões tenham o mesmo comportamento.

**Decisões/requisitos registrados**
- Estudar e portar seletivamente a semântica upstream que mantém obras/estado de Biblioteca independentes por variante.
- Expor preferências globais ordenadas de idioma e filtro Language por Source; EN é idioma explícito, ALL agrega variantes dentro do escopo habilitado e respeita a ordem global.
- Portar agrupamento/expansão de versões alternativas de capítulos, com idioma/origem e abertura da versão exata.
- Estudar navegação de extensões instaladas com obras e menu de contexto por botão direito.
- Estudar as melhorias aprovadas da Biblioteca, cache/prefetch de capas, capa imediata na ficha, Popular Right Now e progresso de obra/capítulo.
- Não portar Pesquisa Global como melhoria: o usuário a considerou ruim e lenta.
- Não assumir correção de seleção de página/Long Strip; manter aceitação específica.
- Não fazer merge total nem copiar funções que não foram elogiadas. Não considerar esses itens implementados no fork antes de port, testes e aceite Windows.

**Estado inicial e branches**
- Moku work/windows-desktop antes do registro: 235f45200c96bc64a82452f8a527932dd8a92bb7.
- Tsunagu work/windows-desktop antes do registro: aa94a932c58cef03aa37fd14db1f5032b773bf87.
- Branches isoladas experiment/chapter-pages-observability criadas para futura instrumentação P0 a partir desses heads. Nenhum arquivo de código foi alterado ao criá-las.
- O experimento anterior experiment/upstream-0.17 permanece separado e não foi promovido.

**Alterações documentais**
- Criado docs/UPSTREAM_017_USER_ACCEPTANCE_2026-12-30.md nos dois forks, com conteúdo idêntico.
- Este registro e os resumos correspondentes foram adicionados ao handoff, à matriz, ao plano de feedback e à revisão da integração upstream.
- DOCUMENTATION_INDEX.md do Moku atualizado para localizar o novo registro e refletir as contagens.

**Verificação**
- Nenhum build ou teste foi executado porque esta etapa não alterou código funcional.
- Nenhum Setup foi gerado.
- Nenhum banco, AppData, backup, extensão de terceiros, instalação local, Suwayomi, main, upstream ou PR foi alterado.


## Integração experimental do leitor upstream 0.17 — primeira fatia (30/12/2026)

**Tipo:** início autorizado de port seletivo do leitor, em branches isoladas. A atividade não representa aceite funcional nem autorização para mesclar.

**Referências exatas**
- Moku upstream v0.17.0: `6f758488e7a35f3d4c73833fbff3936e0e3f180b`.
- Base Moku `work/windows-desktop`: `986db9536f0320a7607a74112d44a56511a82cec`.
- Base Tsunagu `work/windows-desktop`: `296015172b9d55404c51c20244ed03c43e743aa2`.
- Branch isolada Moku: `integration/upstream-017-reader-port-20261230`.
- Branch isolada Tsunagu (documentação/paridade; sem alteração funcional): `integration/upstream-017-reader-port-20261230`.

**Alterações funcionais no Moku**
- `src/lib/components/media/manga/viewer/LongstripViewer.svelte`: renderer adaptado a partir do upstream 0.17.0. O estado de carregamento/resolução passa a ser keyed por `chapterId + localIndex`, evitando que a identidade visual da página dependa apenas do índice mutável da lista concatenada. Foi removida a captura/restauração automática de âncora disparada após cada resolução de imagem; a implementação usa o comportamento de renderização upstream para essa parte.
- Preservados do fork a janela limitada de carregamento e prioridades, a opção `normalizePageSize`, a integração com os retries/cache existentes e uma proteção por epoch para seeks pendentes. Foram mantidos métodos de compatibilidade com o `PageView` atual; os hooks antigos de captura/restauração de âncora são no-op porque o renderer portado não executa esse ciclo por imagem.
- Handlers de pointer down/move/up foram adaptados ao contrato `StripGestureTarget` do fork para preservar drag e gestos.
- Adicionado `src/lib/components/media/manga/viewer/PanelSkeleton.svelte` do upstream para placeholders do renderer.

**Commits e validação**
- Moku: `74ddf95b68f591b4562f2ede658db4577f1ef672` — primeiro port do renderer.
- Moku: `127d864a71d8373a797b145c5a391c5578fb1723` — skeleton upstream.
- Moku: `9cde72be50a477059f7a53e025f10d10ef73211a` — compatibilidade dos handlers pointer.
- PR Moku #2 criada em rascunho: https://github.com/mYagoSec/Moku/pull/2, base `work/windows-desktop`, head `integration/upstream-017-reader-port-20261230`; não mesclada.
- Moku Desktop Validation run `52881525351` e Windows Rust Validation run `52881525270` foram observados em execução. Nenhum resultado final foi declarado neste registro; verificar novamente o estado e associar a validação ao SHA exato do head atualizado.
- Nenhum Setup foi gerado.

**Escopo que permanece pendente**
- Esta é somente a primeira fatia focada em Long Strip; não substitui ainda o conjunto completo de `MangaReader`, `PageView`, Single/Double e fluxo de progresso.
- O retorno/rollback de páginas não está declarado corrigido. Exige CI verde no head final e teste manual no Windows perto do fim do capítulo, durante append/transição automática, além de scroll manual, retorno, retomada e carregamento tardio.
- O código Tsunagu não foi alterado: as rotas e o contrato de conteúdo/páginas ainda não foram modificados.

**Proteções**
- Nenhuma alteração foi feita em `work/windows-desktop`, `main`, upstream, banco, AppData, backups, dados do Suwayomi, extensões de terceiros ou PRs existentes.
- A branch experimental antiga `experiment/upstream-0.17` foi preservada sem alteração.
- Nenhum rollback destrutivo, migration ou alteração de schema foi executado.


## Continuação — rastreamento Long Strip alinhado ao upstream e correção dos contratos de gestos (30/12/2026)

**Alterações adicionais na branch isolada**
- Moku commit `9cde72be50a477059f7a53e025f10d10ef73211a`: handlers pointer adicionados/adaptados no `LongstripViewer.svelte`.
- A primeira validação do frontend encontrou incompatibilidades de integração: identificador duplicado `onPointerDown`, assinatura de `onPointerMove` divergente e ausência do método de mouse-up exigido por `StripGestureTarget`. Esses foram erros introduzidos pelo port, não foram apresentados como defeitos prévios do projeto.
- Moku commit `e51cb2eb6cde7cc2f0941c925ff501dabb2a523c`: removido o identificador duplicado e ajustada a assinatura de pointer move; a validação subsequente ainda apontou ausência de `onMouseUp` na interface do Long Strip.
- Moku commit `81482074fde3254df3f203a148d1c8fca6e19d6e`: adicionado `onMouseUp` para completar a interface de gestos e preservar os caminhos de drag.
- Moku commit `4487b85b425ac2bb6220d33204042317438e3ed1`: `PageView.measureScroll()` passa a determinar a página ativa com a mesma busca binária e regra de centro mais próximo usada pelo upstream 0.17. Foi removida dessa chamada a histerese de `findReadLineSlotIndex` do fork, que podia reter o índice anterior durante a passagem da linha de leitura entre slots. O helper permanece no módulo `scrollHandler.ts`, mas não é mais utilizado nesse rastreamento.
- PR #2 atualizada para descrever essa mudança e seus limites; permanece draft, aberta e não mesclada: https://github.com/mYagoSec/Moku/pull/2.

**Histórico real de CI**
- Run Moku Desktop Validation `52881525351` / Windows Rust Validation `52881525270`: cancelados quando a branch recebeu commits posteriores.
- Moku Desktop Validation `52881629018` falhou no commit `f7f3ef9613f14f4394805380976dc89fc1c43d4d`; diagnóstico Svelte/TypeScript encontrou handlers de pointer duplicados e incompatibilidade com a interface `StripGestureTarget`.
- Moku Desktop Validation `52881769145` falhou após o primeiro ajuste, pois ainda faltava `onMouseUp` na interface de gestos. O restante do workflow foi pulado por causa dessa falha de check.
- Novas validações no HEAD que incluiu o ajuste de gestos e a seleção de página: Moku Desktop Validation `52881959216` e Windows Rust Validation `52881959605`. Estavam pendentes/na fila ao registrar esta entrada; consultar novamente antes de declarar qualquer resultado.

**Estado técnico após esta continuação**
- A mudança em `PageView.measureScroll()` alinha explicitamente a seleção da página ativa ao upstream 0.17; é uma hipótese técnica razoável para a divergência visual, não prova de que o rollback foi resolvido.
- O port ainda é parcial. Os caminhos Single/Double, page panning, page turn e o ciclo integral de navegação/progresso upstream não foram substituídos. Tsunagu não recebeu alteração funcional.
- Não foi gerado Setup nem feito teste manual Windows. O aceite visual e o comportamento próximo à transição automática de capítulo continuam pendentes.


## Integração adicional do page panner upstream 0.17 (30/12/2026)

**Arquivos e commits Moku nesta continuação**
- `src/lib/components/media/manga/lib/pagePan.ts` adicionado do upstream v0.17.0: `f298fea07279b60789e307a9f878e106d9284c9a`.
- `src/lib/components/media/manga/lib/pagePan.test.ts` adicionado do upstream v0.17.0: `252fce6836cd0aa822b3b3c409a4b2048a8c2745`.
- `src/lib/components/media/manga/lib/pagePanner.svelte.ts` adicionado do upstream v0.17.0: `b8cc8d75a1de69445d6b23a362eddd044ca2b2a9`.
- `src/lib/components/media/manga/lib/inspectGestures.ts` recebeu a geometria `inspectPanRange` do upstream e o clamp passou a respeitar a transformação/retângulo realmente desenhado: `fcc0d472e777a86ccc13f0a7b0474c205e6a18e2`.
- `src/lib/components/media/manga/PageView.svelte` integra o panner, panReading/panVertical, entrada na página, wheel, scrollend e animação de glide; `restoreOffset` marca a chave capítulo/página para não sobrescrever o offset de retomada: `59a5e61cba1d95e15196a5f9869913c2c1a0655f` e `26bda676419dbed066b792e9fc28c7683fe4189d`.
- `src/lib/components/media/manga/MangaReader.svelte` tenta pan antes de virar páginas, roteia o wheel que chega à borda e define o canto de entrada ao avançar/voltar: `f036ec2b68c0cc5e2bcd28715cab2ef4abb7d1cb`.

**Comportamentos que precisam ser testados**
- Single/Double com páginas maiores do que o viewport: pan horizontal/vertical antes da virada, scroll wheel no sentido correto, RTL e LTR, zoom e pinch.
- Avanço e retorno de página: a página nova entra pela borda/canto apropriado; retomar uma página salva preserva o offset em vez de resetar.
- Long Strip continua usando o renderer upstream adaptado, com seleção de slot alinhada ao algoritmo upstream 0.17 e sem a histerese anterior do fork.
- Os testes unitários upstream `pagePan.test.ts` foram adicionados, mas ainda não foram validados pelo CI no HEAD final desta continuação.

**CI / HEAD**
- Após os commits de código, Moku Desktop Validation `52882212701` e Windows Rust Validation `52882212643` foram observados em execução no HEAD `26bda676419dbed066b792e9fc28c7683fe4189d`. Status final ainda pendente neste registro.
- PR #2 continua draft e não mesclada. Não foi criado Setup nem efetuado teste manual no Windows.
- Esta etapa não alterou código Tsunagu; a branch Tsunagu recebeu somente o espelho documental deste registro.


## Correção de duplicação em inspectGestures após integração do panner (30/12/2026)

- O Moku Desktop Validation run `52882389906`, no HEAD `7beebf2e002ba436e461d7f3d76c00df9ed1e739`, falhou em Svelte/TypeScript. O erro apontado foi a duplicação de duas declarações idênticas de `clampInspectPan` em `src/lib/components/media/manga/lib/inspectGestures.ts`, causada ao incorporar o bloco upstream de `inspectPanRange` e também adicionar manualmente a função de clamp.
- Removida a segunda declaração duplicada e mantida uma única versão baseada em `inspectPanRange`.
- Moku fix commit: `c0a071900719ad824cf088d122b15ffcf4f3581c`.
- Após a correção, a branch Moku PR #2 reportou HEAD `c0a071900719ad824cf088d122b15ffcf4f3581c`, draft/open/not merged/mergeable. No momento desta entrada, ainda não havia um run CI retornado para este SHA; não declarar os checks verdes até consultar os runs do HEAD exato.
- O código Tsunagu permanece sem alterações funcionais. Nenhum Setup ou teste manual Windows foi feito.


## Resultado da primeira validação completa do frontend e testes nativos (30/12/2026)

- HEAD funcional/documental avaliado: Moku `147748ad7cc90fa05aed3fb130cac4aec478a6e2`; upstream de referência permanece `6f758488e7a35f3d4c73833fbff3936e0e3f180b`.
- Moku Desktop Validation run `52882624970`: **success**. Svelte/TypeScript diagnostics, interface translation checks, unit tests e production frontend build concluíram todos com sucesso.
- Windows Rust Validation run `52882624926`: a etapa **Run Windows Rust unit tests** concluiu com **success**. No instante desta consulta, o job/workflow ainda aparecia `in_progress` somente em etapas posteriores de limpeza/cache; por precisão, não registrar o workflow inteiro como concluído até confirmar o status final.
- O sucesso do frontend elimina os erros de compilação que ocorreram nos heads anteriores e valida a compilação, testes unitários e build estático no SHA de código atual.
- Não houve Setup, teste visual no Windows, nem aceite manual do Long Strip. O rollback de páginas continua sem declaração de correção/aceite.
- A PR #2 segue draft, aberta, não mesclada. Nenhum código funcional foi alterado depois do SHA testado; este registro é documental.


## Continuação do port — retenção Long Strip e ProgressSaver (30/12/2026)

**Retenção de capítulos no Long Strip**
- Moku commit `61dbb338d52faaff62dd111c78770d9fbcfdab50`: portado o mecanismo upstream de retenção limitada no `PageView.svelte`, mantendo o capítulo ativo e dois anteriores; capítulos anteriores são removidos somente quando há um slot-âncora disponível.
- Moku commit `9513ca906049e77cc457a18a3bcfffa434e6b19c`: após a mudança de `stripChunks`, a correção preserva o mesmo índice de leitura depois da reconciliação do DOM e atualiza a janela de carregamento do filho. A posição de progresso deixa de depender de um índice antigo durante o corte do DOM.
- A remoção usa `LongstripViewer.holdInPlace()` para compensar a alteração do layout sem saltar a posição visual. Não remove os dois capítulos imediatamente anteriores ao ativo.

**ProgressSaver**
- Moku commits `4a3deb640f8f88921da8584e96f1b622cd8c27f2` e `6f819043287b91c3067878e0d49050cf523f344a`: adicionado `progressSaver.ts` e testes unitários do mecanismo de fila.
- Moku commit `ac542d8cf6c2cad649ebb248b49601b39b35bbd3`: `MangaReader.svelte` passa a usar ProgressSaver e faz flush quando a identidade capítulo/obra muda.
- Moku commit `aaacf803519367fa94edd4881292f799abea93e2`: removido o import direto não mais utilizado do adaptador Tsunagu no componente.
- O módulo preserva o payload do fork, inclusive `completed`; a fila envia posição pendente antes de substituir por posição de outro capítulo/obra, coalesce atualizações do mesmo capítulo, e descarta posição antiga quando a leitura já foi marcada como concluída.
- Testes cobrem troca de capítulo, coalescência, progresso completo e descarte após conclusão.

**CI / limites**
- O CI do commit `9513ca906049e77cc457a18a3bcfffa434e6b19c` foi iniciado (Desktop run `52883405741`, Windows Rust run `52883405681`); consultar os resultados, pois o HEAD depois recebeu a integração do ProgressSaver.
- HEAD de código/documentação atual: `aaacf803519367fa94edd4881292f799abea93e2`; ainda requer nova validação completa no HEAD exato.
- PR #2 continua draft, aberta e não mesclada. Não foi gerado Setup, nem feito teste visual no Windows. O rollback continua sem aceite funcional.
- Tsunagu recebeu somente espelho documental; nenhuma alteração funcional/backend foi feita.


## Continuação — retenção, ProgressSaver e compatibilidade CSS zoom (30/12/2026)

**Retenção Long Strip**
- Commit Moku `61dbb338d52faaff62dd111c78770d9fbcfdab50`: portado o mecanismo upstream de manter o capítulo atual e dois anteriores no DOM.
- Commit Moku `9513ca906049e77cc457a18a3bcfffa434e6b19c`: após a reconciliação do DOM, o índice ativo de leitura é preservado e a janela de carregamento do filho é atualizada. O corte usa `LongstripViewer.holdInPlace()` e um slot-âncora ainda visível para não deslocar a leitura.

**ProgressSaver**
- Commits Moku `4a3deb640f8f88921da8584e96f1b622cd8c27f2` e `6f819043287b91c3067878e0d49050cf523f344a`: módulo de fila de progresso e testes unitários.
- Commit Moku `ac542d8cf6c2cad649ebb248b49601b39b35bbd3`: MangaReader usa ProgressSaver, faz flush na mudança de capítulo/obra, mantém o flag `completed` e descarta a posição de retomada quando o capítulo já foi marcado como concluído.
- Commit Moku `aaacf803519367fa94edd4881292f799abea93e2`: removido import direto do adaptador que deixou de ser usado.

**Correção do modelo de zoom para pan**
- Commit Moku `cced095d1f671ef5f7cd84d92acbe245d19e83ff`: `readerZoomLayout.ts` agora inclui um helper puro para compor transform e CSS zoom.
- Commit Moku `b654dd8604f61d8ef916bc97f7870ca49cece7fe`: o cálculo de geometria do pan em `inspectGestures.ts` passa a considerar `getComputedStyle(.inspect-wrap).zoom`, compondo escala e translação com o transform efetivamente desenhado. Isso é necessário porque Single/Double do fork usam CSS `zoom`, ao contrário do `transform: scale()` do upstream.
- Commit Moku `706dd3d05f22d8511f46ec12d1154cd8b5f77381`: testes unitários da composição CSS zoom/transform.
- CI Desktop run `52883718957` no SHA `9ba0f941d3f2047b1a9d8c2632cf7ec4b09b7edb` falhou em Svelte/TypeScript somente nos mocks do ProgressSaver: os testes retornavam `Promise<void>`, enquanto o callback de produção estava tipado com `Promise<ReadingProgress>`. O tipo de injeção do módulo foi corrigido para `Promise<unknown>` sem relaxar o tipo do payload.
- Commit Moku `760da68fcb9f949cce0260034e95dc3fdd42d42f`: correção do tipo de retorno do adaptador de teste.

**Histórico de CI nesta continuação**
- Desktop run `52883405741` no SHA `9513ca906049e77cc457a18a3bcfffa434e6b19c`: success (código de retenção Long Strip; anterior ao ProgressSaver).
- Windows Rust run `52883405681` no mesmo SHA: cancelled após novo commit.
- Desktop run `52883718957` no SHA `9ba0f941d3f2047b1a9d8c2632cf7ec4b09b7edb`: failure pelos cinco erros de retorno do mock descritos acima.
- Windows Rust run `52883718946` nesse SHA: cancelled.
- HEAD atual com correção do ProgressSaver e CSS zoom: `760da68fcb9f949cce0260034e95dc3fdd42d42f`. CI completo nesse SHA ainda pendente; consultar antes de declarar verde.
- Nenhum Setup ou teste manual no Windows foi feito. PR #2 continua draft e não mesclada. Tsunagu recebeu somente este espelho documental; código backend não foi alterado.


## Validação da revisão consolidada do leitor — resultado (30/12/2026)

**HEAD de código avaliado:** Moku `690b3dfb7ecd9c6ec2fcbe0332d96965f6230b8d`; PR #2 permanece draft, aberta e não mesclada.

**Moku Desktop Validation**
- Run `52884412005` no HEAD exato `690b3dfb7ecd9c6ec2fcbe0332d96965f6230b8d`: workflow **success**.
- Svelte/TypeScript diagnostics: success; Interface translation checks: success; Unit tests: success; Production frontend build: success.
- Logs do passo de testes registram **618 testes, 618 pass, 0 fail**. Os novos testes de ProgressSaver cobrem flush antes da troca de capítulo, coalescência no mesmo capítulo, capítulo completo e limpeza da retomada; testes de pan cobrem CSS zoom e transform.

**Windows Rust Validation**
- Run `52884412020` no mesmo HEAD: o passo `Run Windows Rust unit tests` terminou com **success**.
- Na última consulta do job, as etapas pós-teste (limpeza do cache/checkout) ainda apareciam em execução; não declarar o workflow inteiro encerrado até uma consulta final confirmar status/conclusion do run.

**Correções integradas depois da validação intermediária**
- ProgressSaver passou a receber a função de envio por injeção, evitando importar o adaptador Tsunagu no executor Node dos testes (commits `2f526b93bc64ca5d3e91fe156bf0c1db5ac7236e`, `998d30291f61305a87966794125f48e2dc9febd4`). O MangaReader mantém a chamada real ao Tsunagu.
- `PageView` preserva o índice ativo quando apenas anexa o capítulo seguinte ao Long Strip; só troca capítulo-base reseta. Trim atualiza a raiz e recalcula índice após DOM tick (commit `b55667dc60edab1cbd8f2412ff25a1681e02ee96`).
- O efeito de troca de capítulo rastreia também `activeManga.id`, garantindo flush quando a identidade da obra muda (commit `690b3dfb7ecd9c6ec2fcbe0332d96965f6230b8d`).

**Aceite ainda pendente**
- Nenhum Setup foi gerado e nenhum teste visual foi realizado no Windows do usuário.
- O rollback de páginas não está declarado corrigido. Exigir validação manual do Long Strip atravessando 4+ capítulos, append automático no final, scroll para trás, trim/remoção, progresso e retomada; Single/Double com pan/zoom/wheel/RTL/LTR.
- PR #2 continua draft. Tsunagu recebeu somente este espelho documental; código backend não foi alterado.


## Candidato Moku Test 0.17.1 — artefato gerado e verificado (31/12/2026)

Branch/PR:
- Moku branch: integration/upstream-017-reader-port-20261230.
- Código do leitor previamente validado: 690b3dfb7ecd9c6ec2fcbe0332d96965f6230b8d.
- Moku HEAD no build: 0aea6bb254629ce4c2cdee75e861f5921fa2deaa. O delta após o SHA funcional validado contém alterações de versão, workflow e documentação, sem alteração funcional do leitor.
- PR #2: aberta, draft, não mesclada. Base work/windows-desktop.
- Tsunagu: SHA 296015172b9d55404c51c20244ed03c43e743aa2, sem mudanças de backend nesta rodada.

CI:
- Moku Desktop Validation run 52897316109: success; Svelte/TypeScript, traduções, testes unitários e build de produção.
- Unit tests: 618 pass, 0 fail.
- Windows Rust Validation run 52897316069: success, incluindo Run Windows Rust unit tests.
- Tsunagu CI run 52856369118 no SHA exato acima: success.

Build Windows Test Installer:
- Workflow run 52897308471 (#200): success.
- Etapas aprovadas: validações exatas Moku/Tsunagu, checkout dos dois forks, Go, Rust, pnpm, Node, dependências, compilação backend Tsunagu, Java 21, Gradle, sandbox JAR, runtime Java reduzido, validação dos componentes, build desktop, validação do arquivo Setup e upload.
- Tauri foi invocado com target x86_64-pc-windows-msvc e config src-tauri/tauri.windows.conf.json.
- Produto/identificador: Moku Test / io.github.MokuProject.Moku.Test. Hooks usados: src-tauri/installer-hooks-test.nsh, macros vazias, sem encerramento global de processos ou alterações de firewall.

Artefato verificado:
- GitHub Actions artifact ID: 18303002278; retenção anunciada até 14/01/2027.
- ZIP: Moku-Test-Windows-x64-0aea6bb254629ce4c2cdee75e861f5921fa2deaa.
- Conteúdo exato (3 arquivos): BUILD-MANIFEST.txt, Moku-Test_0.17.1_x64-setup.exe, Moku-Test_0.17.1_x64-setup.exe.sha256.
- Setup: 125.082.370 bytes.
- SHA-256 recalculado: 9ea125dcae2c3d8014a763bdd7681016c9e0521473d0f61506ad26c50fe9b831; idêntico ao sidecar e ao manifesto.
- O manifesto registra Moku SHA/CI runs e Tsunagu SHA/CI run.

Observação de arquitetura:
A inspeção estática do envelope NSIS mostra PE32/i386 (launcher). O workflow construiu explicitamente com target x86_64-pc-windows-msvc; o executável interno instalado não foi extraído/inspecionado separadamente nesta etapa. A validação definitiva da arquitetura do aplicativo e do comportamento real será feita no Windows.

Aceite ainda pendente:
O Setup existir e a CI estar verde não prova que a regressão de retorno/repetição de páginas foi resolvida. Próximo passo é o teste manual do usuário: Long Strip com 4+ capítulos, auto-append, fim/transição, scroll para trás, trim, progresso e retomada; Single/Double com página maior que viewport, pan/zoom/wheel, RTL/LTR, seek e retomada. A regra aprovada permanece: capítulo diferente começa na página 1; reabrir o mesmo capítulo retoma a posição. Não mesclar PR #2 antes do aceite.


## Rejeição funcional do Moku Test 0.17.1 e correção inicial do leitor — 31/12/2026

### Solicitação, decisão e baseline

- Solicitação do usuário: corrigir primeiro o leitor Moku upstream 0.17 integrado ao fork, pois o Setup 0.17.1 mantém/piorou o retorno de páginas no Long Strip e a barra inferior fica cortada em janela não maximizada; só depois avançar para os recursos de extensões aceitos no teste do upstream 0.17.
- Decisão explícita: prioridade reader-first substitui a prioridade extension-first de 29/12/2026; não fazer merge amplo, não atualizar `main`, upstream, branches estáveis, PRs ou dados locais; PR experimental permanece draft e sem merge. Pesquisa Global segue fora do escopo aprovado.
- Repositórios: `mYagoSec/Moku` e `mYagoSec/Tsunagu`.
- Branch de trabalho isolada: `integration/upstream-017-reader-port-20261230`.
- Moku HEAD inicial deste bloco: `3d24b1db2e5f91545a83916d8ff5d0bb0392ccb0`; Moku base estável então registrada: `work/windows-desktop` `986db9536f0320a7607a74112d44a56511a82cec`.
- Tsunagu HEAD inicial: `df7f75bb86ed5965e2c0fcbaac77fe514e22b1d7`; não houve alteração funcional do backend nesta atividade.
- Upstream Moku 0.17.0 consultado no SHA `6f758488e7a35f3d4c73833fbff3936e0e3f180b`.
- PR Moku #2: aberta, draft, base `work/windows-desktop`, sem merge.

### Documentação consultada

- `DOCUMENTATION_INDEX.md` do Moku, blob `9dca5f6ebe8fb6a62692860a75bce29dd7e32f55`; índice canônico do conjunto Moku/Tsunagu. Não existe índice paralelo no Tsunagu e não foi criado.
- Handoffs/contexto/matriz/feedback/ADR-0001 em ambos os forks; READMEs do Moku e Tsunagu e CONTRIBUTING do Moku.
- Auditorias Moku: `docs/audits/1 SUWAYOMI_FULL_ARCHITECTURE_AUDIT.md` blob `153d76c752d054679eaf2c87f8aadd8215dc04d4`; `docs/audits/2 MOKU_TSUNAGU_FULL_ARCHITECTURE_AUDIT.md` blob `165208d0266d8a92ba1d1f71f545b17802274213`; `docs/audits/3 SUWAYOMI_MOKU_TSUNAGU_CORRELATION.md` blob `23e80a8a54b045b0fe17d03de18957c10bfa8ce5`.
- Também consultados: `docs/MOKU_TEST_DIAGNOSTICS_2026-12-30.md`, `docs/EXTENSION_PORTABILITY_AND_MULTILINGUAL_SOURCE_PLAN_2026-12-30.md`, `docs/READER_NAVIGATION_REGRESSION_2026-12-30.md` blob `d92786bd6eb603bc49a3b52125a7eb4fb43cb7c4`, `docs/READER_RELIABILITY_CONTINUITY_2026-12-29.md`, `docs/BUILD_VERSIONING_POLICY.md`, `docs/UPSTREAM_017_INTEGRATION_REVIEW_2026-12-30.md` blob `d488680a5b8d1524cf8dfd2bb2cc004886d38813` e `docs/UPSTREAM_017_USER_ACCEPTANCE_2026-12-30.md` blob `0745e2ee3d393c718412728becf543ee6bf6f236`.
- Estado compartilhado antes da atualização: `CURRENT_HANDOFF.md`, `PROJECT_CONTEXT.md`, `PROJECT_READINESS_MATRIX.md`, `USER_FEEDBACK_AND_REMEDIATION_PLAN.md`, `docs/EXECUTION_LOG.md`, `docs/READER_NAVIGATION_REGRESSION_2026-12-30.md` e documentos de aceitação/revisão foram comparados entre os forks. As cópias de continuidade compartilhadas citadas foram idênticas. ADR-0001 mantém divergência histórica entre cópias e não foi alterado porque esta tarefa não toma nova decisão sobre identidade de extensões.

### Verificação do Setup 0.17.1 reprovado funcionalmente

- Moku Desktop Validation run `52897316109`, SHA `0aea6bb254629ce4c2cdee75e861f5921fa2deaa`: success; 618 testes passaram.
- Windows Rust Validation run `52897316069`: success.
- Tsunagu CI run `52856369118`, SHA `296015172b9d55404c51c20244ed03c43e743aa2`: success.
- Windows Test Installer run `52897308471`, artifact `18303002278`: Setup `Moku-Test_0.17.1_x64-setup.exe`, 125.082.370 bytes, SHA-256 `9ea125dcae2c3d8014a763bdd7681016c9e0521473d0f61506ad26c50fe9b831`.
- O usuário testou este Setup e reprovou a aceitação funcional: rollback/repetição de páginas continua e foi percebido com mais frequência; barra inferior é cortada com janela não maximizada. CI/build/artefato válido não constituem aceite do leitor.

### Investigação e evidências no código

- Comparado o leitor do Moku upstream SHA `6f758488e7a35f3d4c73833fbff3936e0e3f180b` com o Moku fork na branch experimental SHA `3d24b1db2e5f91545a83916d8ff5d0bb0392ccb0` e a base `work/windows-desktop` SHA `986db9536f0320a7607a74112d44a56511a82cec`.
- `src/lib/components/media/manga/viewer/LongstripViewer.svelte`: na build 0.17.1, `captureAnchor()`, `restoreAnchor()` e `cancelPendingAnchorRestore()` eram no-op. `loadPage` inseria a imagem após resolver URL, sem decode prévio das dimensões; a proporção real era atualizada no `onload`. A base anterior do fork executava `Image.decode()`, reservava a proporção real antes de inserir a imagem e preservava a página sob a read-line.
- `src/lib/components/media/manga/PageView.svelte`: o índice ativo usava regra inline de lower-bound/nearest-center. Reutilizar exatamente a mesma regra para selecionar a âncora evita preservar uma página diferente daquela que controla o progresso.
- `src/lib/components/media/manga/ReaderProgressBar.svelte`: a barra inferior usava `width: min(1320px, calc(100vw - var(--sp-8)))`; a raiz do leitor pode estabelecer containing block por transform, portanto a largura global do viewport não representa necessariamente a janela/contêiner efetivo.
- Hipótese, não conclusão: a alteração tardia de altura das páginas pode mover a página que cruza a linha de leitura e produzir saltos/retorno visual. Só teste integrado e reprodução real podem confirmar causalidade.

### Alterações funcionais no Moku

Commit `7932af56fbad07a370e79477aaa4c6a40bc74ce7` — [Fix: Restore Long Strip Layout Anchoring and Responsive Progress Bar](https://github.com/mYagoSec/Moku/commit/7932af56fbad07a370e79477aaa4c6a40bc74ce7). Atualização da branch realizada como fast-forward com expected parent SHA `3d24b1db2e5f91545a83916d8ff5d0bb0392ccb0`; não foi usado force.

Arquivos:
- `src/lib/components/media/manga/viewer/LongstripViewer.svelte`: restaura pré-decode das imagens e aplica a proporção antes de mostrar; reintroduz `ScrollAnchorCoordinator`/captura/restauração pela página sob read-line; usa a mesma regra sem histerese do PageView; cancela âncora pendente em navegação/scroll manual, troca de capítulo e cleanup; mantém keys estáveis `chapterId + localIndex`, janela limitada, retries e guards da integração.
- `src/lib/components/media/manga/PageView.svelte`: usa `findReadLineSlotIndex` para compartilhar exatamente a regra de página ativa com a âncora.
- `src/lib/components/media/manga/ReaderProgressBar.svelte`: barra inferior passa a limitar left/right ao containing block/contêiner do leitor, com margens e máximo 1320px, eliminando o cálculo baseado em `100vw`.

GitHub API operações executadas sem shell local: criar blobs, criar tree baseado no tree `0f9b31c35c50bb914438e0da482063807ca9b34c`, criar commit com parent `3d24b1db2e5f91545a83916d8ff5d0bb0392ccb0` e atualizar somente a branch experimental com expected SHA. Tree do commit `07646f647e476bd68c906388add65a48fb1a8fe3`. Blobs funcionais: LongstripViewer `6e417da124ec5b5edfb4ea3a9a18ee996d35dd69`; PageView `036e288f5e7f482d047b5654febbb37bb2093541`; ReaderProgressBar `4cd5a60b0051531e28ad57db4670a4094c8e08b8`.

### Testes, CI e limitações

- Validação estrutural dos três blobs recém-criados pelo GitHub: confirmou remoção dos stubs no-op, presença de pré-decode, captura/restauração de âncora, cancelamento em scroll manual, função compartilhada de seleção e ausência do cálculo de largura `100vw` na barra inferior.
- Moku Desktop Validation run `52920742286`: queued no commit `7932af56fbad07a370e79477aaa4c6a40bc74ce7` no momento desta entrada.
- Moku Windows Rust Validation run `52920742289`: queued no mesmo SHA.
- Testes locais `pnpm check`, `pnpm test`, build frontend/Tauri: não executados nesta sessão; nenhum checkout local disponível nesta execução.
- Teste visual Windows, sessão de 4+ capítulos, auto-append, scroll reverso, trim, troca de capítulo, retomada e redimensionamento de janela: pendentes.
- Nenhum Setup novo foi produzido, nenhum artefato novo foi publicado e nenhum dado/backup local, banco, extensão de terceiros, `main`, upstream, branch estável ou PR foi modificado/mesclado.
- Tsunagu recebeu apenas a cópia documental compartilhada; não houve commit de código no backend.
- Próxima ação: aguardar/consultar os dois runs no SHA exato; corrigir eventuais falhas; depois executar os testes visuais/funcionais Windows antes de declarar resolução e antes de iniciar o port das melhorias de extensões.


## Resultado dos workflows no SHA 7932af5 — 31/12/2026

- Moku Desktop Validation run `52920742286`, commit `7932af56fbad07a370e79477aaa4c6a40bc74ce7`: workflow success. Job `Frontend check, tests and static build` (`163839942055`) passou Svelte/TypeScript diagnostics, interface translation checks, unit tests e production frontend build. Log de teste: `tests 618`, `pass 618`; sem falhas reportadas.
- Windows Rust Validation run `52920742289`, mesmo commit: workflow success. Job `Windows Tauri library tests` (`163839942518`) terminou `13 passed; 0 failed`.
- Os workflows foram consultados novamente após o estado queued inicial; ambos agora estão `completed/success`.
- Não foi executado teste visual/funcional do aplicativo no Windows do usuário. Não foram testados Long Strip 4+ capítulos, late image decode em sessão real, auto-append, retorno manual, trim, retomada, nem layout da barra em janela redimensionada. Nenhum Setup novo foi gerado. Portanto, o patch passou CI, mas o bug ainda não pode ser declarado corrigido.


## Commits de sincronização documental e conferência das cópias — 31/12/2026

- Moku documentação inicial: commit `9f2600a3ee5f0c04083bcf7182010ece66e6e6a2` (fast-forward de parent `7932af56fbad07a370e79477aaa4c6a40bc74ce7`), atualizou `CURRENT_HANDOFF.md`, `PROJECT_CONTEXT.md`, `PROJECT_READINESS_MATRIX.md`, `USER_FEEDBACK_AND_REMEDIATION_PLAN.md`, `docs/EXECUTION_LOG.md`, `docs/READER_NAVIGATION_REGRESSION_2026-12-30.md`, `docs/UPSTREAM_017_INTEGRATION_REVIEW_2026-12-30.md` e o índice canônico `DOCUMENTATION_INDEX.md`.
- Tsunagu espelho documental: commit `6caa7b2cb904b76624ce5822e2e0577b55f84ac1` (parent `df7f75bb86ed5965e2c0fcbaac77fe514e22b1d7`), atualizou as sete cópias compartilhadas; sem alterações funcionais do backend.
- Após confirmação dos workflows, Moku commit `f8e15dd8fe298ddf7d66367cfad8633536526f3b` e Tsunagu commit `2dd59f6134964c09816eb33866452d093edec078` registraram o resultado 618/618 frontend e 13/13 Rust nos documentos compartilhados. Ambos foram fast-forward com expected parent SHA.
- Comparação pós-commit dos blobs confirmou igualdade byte a byte entre os forks para `CURRENT_HANDOFF.md`, `PROJECT_CONTEXT.md`, `PROJECT_READINESS_MATRIX.md`, `USER_FEEDBACK_AND_REMEDIATION_PLAN.md`, `docs/EXECUTION_LOG.md`, `docs/READER_NAVIGATION_REGRESSION_2026-12-30.md`, `docs/UPSTREAM_017_INTEGRATION_REVIEW_2026-12-30.md` e `docs/UPSTREAM_017_USER_ACCEPTANCE_2026-12-30.md`.
- `DOCUMENTATION_INDEX.md` permanece somente no Moku como índice canônico único; atualizado no commit `9f2600a3ee5f0c04083bcf7182010ece66e6e6a2`. Não houve criação/remoção/renomeação de Markdown; contagens catalogadas mantidas.
- ADR-0001 tem divergência histórica entre Moku e Tsunagu (os snapshots não são cópias byte a byte idênticas). Não foi reescrito nesta etapa de leitor, pois nenhuma decisão sobre identidade/migração de extensões foi tomada; o index já identifica a diferença para revisão quando esse assunto voltar a ser trabalhado.


## Comparação estrutural adicional do reader tree — 31/12/2026

- Consultados recursivamente os Git trees do Moku upstream `6f758488e7a35f3d4c73833fbff3936e0e3f180b` e do fork (tree da correção `07646f647e476bd68c906388add65a48fb1a8fe3`), filtrando `src/lib/components/media/manga/` e reader state.
- Resultado: 33 entradas upstream e 51 no fork, incluindo diretórios. Único arquivo-fonte do upstream sem caminho equivalente no fork: `lib/pageTurn.svelte.ts`. Inspecionada a função correspondente no fork `PageView.svelte`: `runPeelAnim` e `runSpreadPeelAnim` executam animação single/spread diretamente, usando `peelGeometry`, `easeOutCubic`, `PEEL_MS` e `FLIP_MS`; por isso não se adicionou o helper como arquivo duplicado.
- O fork tem 19 helpers/testes adicionais sem caminho correspondente no upstream: chapterStartPolicy, pageGroups, pageNormalization, progressSaver tests, readerTransitionGuard, readerZoomLayout, scrollHandler, seekActivation, stripAppendGuard, stripLoadWindow e zoomHelpers. Existem 22 caminhos compartilhados com hashes/content diferente, incluindo componentes e lógica de reader. Diferenças requerem revisão funcional; não são automaticamente ausências.
- Esta inspeção é estrutural e direcionada, não é uma auditoria completa de paridade funcional. Nenhum código funcional foi alterado por este passo; continua pendente validação real do leitor no Windows.


## Segunda correção experimental de rollback: ordem síncrona do trim — 31/12/2026

### Investigação e evidência

- Consultado upstream Moku `PageView.svelte` no SHA `6f758488e7a35f3d4c73833fbff3936e0e3f180b`, linhas 145–180. Upstream remove chunks e chama `strip.notifyScrollCenter(rebasedIndex)` dentro do callback síncrono de `holdInPlace`; o helper depois aguarda `tick()` e ajusta o scroll físico.
- Consultado fork Moku `PageView.svelte` antes do patch, blob `036e288f5e7f482d047b5654febbb37bb2093541`, linhas 201–234. A remoção ocorria no callback, mas rebase de `lastCenterIdx`, atualização de `lastTrackedPage/Chapter` e `notifyScrollCenter` eram adiados para `.then()` pós-`tick()`.
- Histórico dos commits que introduziram a adaptação: `61dbb338d52faaff62dd111c78770d9fbcfdab50` (port bounded trim), `9513ca906049e77cc457a18a3bcfffa434e6b19c` (rebase pós-tick), `b55667dc60edab1cbd8f2412ff25a1681e02ee96` (identidade de raiz ao append/trim).
- A diferença temporal poderia reaplicar um índice calculado antes da remoção depois que a lista/DOM já mudou. Plausível para rollback perto de auto-append/trim; não é causa raiz confirmada.

### Alteração

Moku commit `ccfcffd8e99c02c3f78c305769f20bf19fd1aa51` — [Fix: Rebase Long Strip trim index before layout restoration](https://github.com/mYagoSec/Moku/commit/ccfcffd8e99c02c3f78c305769f20bf19fd1aa51). Parent `dda3251efe0750bc01d8af49782dfa290361027d`; branch `integration/upstream-017-reader-port-20261230`; force não utilizado; expected parent verificado.

Arquivo alterado:
- `src/lib/components/media/manga/PageView.svelte`: captura a página lógica atual antes do trim; dentro do callback síncrono atualiza raiz/chunks, índice rebaseado, tracking local por capítulo/página e notifica o novo centro. Removida a mutação lógica adiada no `.then()`; `LongstripViewer.holdInPlace` continua compensando somente a posição física depois do DOM tick.

Blob novo `378aded12094bde1bebb578644525edd370bef53`; tree `f893f0a29199ffb3ac82f3c0ceee9edbcd772326`.

### Testes e limites

- Inspeção estrutural do patch confirmou um único arquivo funcional alterado e a mudança de ordenação descrita.
- Nenhum teste local ou teste funcional de aplicativo foi executado nesta etapa.
- CI ainda não tinha criado runs para o novo SHA no momento do commit; consultar Actions depois.
- O patch depende de CI e de teste manual no Windows: 4+ capítulos, auto-append, trim repetido, scroll para trás/frente durante mudanças, capítulo atual/progresso, retomada e barra inferior em janela redimensionada.
- Nenhum Setup novo foi produzido; nenhum merge, alteração upstream, main, branch estável, banco, backup ou dado local.


## Resultado da CI da correção de ordem do trim — 31/12/2026

- Moku Desktop Validation run `52922514808`, commit `ccfcffd8e99c02c3f78c305769f20bf19fd1aa51`, job `163845786383`: success. Svelte/TypeScript: 0 erros e 41 warnings; checks de tradução passaram; unit tests `618` / `618` passaram; production frontend build passou.
- Windows Rust Validation run `52922514773`, mesmo SHA, job `163845786647`: success; `13 passed; 0 failed`.
- O patch de trim foi submetido a CI por PR; os dois workflows completaram com sucesso no SHA exato. Não houve novo teste local, visual ou funcional do usuário.
- Nenhum Setup novo foi gerado; o rollback permanece aberto até teste Windows no Long Strip com append/trim, navegação manual e retomada. A responsividade da barra inferior também depende de validação visual.


## Identificação final dos commits de sincronização documental — 31/12/2026

- Moku: commit documental `6bb6025f7f35574ae954d94d3923decec5cb5eb9` — registra a segunda diferença temporal de trim e a CI concluída no SHA de código `ccfcffd8e99c02c3f78c305769f20bf19fd1aa51`.
- Tsunagu: espelho documental `b85d8e5fe7400149331f82cd2d7057dc6a9f3147`; nenhuma alteração funcional no backend.
- Ambos são commits encadeados por fast-forward sobre os respectivos heads anteriores. O commit de código do leitor está na ancestralidade Moku; a PR #2 continua draft, sem merge.
- Conferência após a sincronização: os documentos compartilhados recebem os mesmos blobs Git nos dois forks. O índice canônico continua apenas no Moku e não foi necessário mudar seus caminhos/totais.


## Reserva e preparação do candidato Moku Test 0.17.2 — 31/12/2026

### Estado inicial e decisão de versionamento
- Branch Moku: `integration/upstream-017-reader-port-20261230`, SHA inicial `bb59c3c98650aa377724afb535de22fac7e7b93a`.
- Branch Tsunagu usada pelo instalador: `work/windows-desktop`, SHA `296015172b9d55404c51c20244ed03c43e743aa2`; CI aprovado em run `52856369118`.
- Moku Desktop Validation run `52924244436`, SHA `bb59c3c98650aa377724afb535de22fac7e7b93a`: success; 622/622 testes, 0 erros Svelte/TypeScript (41 warnings), traduções e build de produção passaram.
- Windows Rust Validation run `52924244350`, mesmo SHA: success; 13/13 testes Rust passaram.
- Versão anterior `0.17.1` foi entregue e reprovada funcionalmente; versão consumida conforme `docs/BUILD_VERSIONING_POLICY.md`. Reservado PATCH exclusivo `0.17.2`.

### Arquivos versionados
- `package.json`: 0.17.1 → 0.17.2.
- `src-tauri/tauri.conf.json`: 0.17.1 → 0.17.2.
- `src-tauri/Cargo.toml` e a entrada do pacote Moku em `src-tauri/Cargo.lock`: 0.17.1 → 0.17.2.
- `nix/versions.nix` e `packaging/moku/PKGBUILD`: versão Moku 0.17.2.
- `.github/workflows/windows-test-build.yml`: comentário/identificação do candidato 0.17.2 alterado deliberadamente para disparar somente o instalador Setup no branch experimental; o workflow continua exigindo CI no SHA Moku exato e CI no SHA Tsunagu exato.
- `src/lib/components/settings/sections/AboutSettings.svelte` já usa `platformService.getVersion()`; não foi inserida versão hardcoded no About.

### Artefato
No momento desta entrada, a mudança de versão/workflow está sendo preparada para o commit de candidato; ainda não existe Setup 0.17.2 nem SHA-256. A versão só ficará definitivamente consumida se o workflow produzir o Setup. Após o run, registrar Moku SHA, Tsunagu SHA, workflow/run, artefato, tamanho e SHA-256 na política antes de entregar.


## Setup Moku Test 0.17.2 gerado e verificado — 31/12/2026

### Objetivo e estado inicial

- Objetivo: produzir somente um Setup Windows x64 para retestar os ajustes do leitor, depois do CI do código no SHA exato.
- Moku branch `integration/upstream-017-reader-port-20261230`: SHA inicial `bb59c3c98650aa377724afb535de22fac7e7b93a`; versão anterior `0.17.1` consumida/reprovada pelo usuário.
- Tsunagu branch `work/windows-desktop` pinada para o empacotamento: `296015172b9d55404c51c20244ed03c43e743aa2`, CI run `52856369118` success.
- Versão exclusiva reservada: `0.17.2`. Arquivos de versão Moku atualizados: `package.json`, `src-tauri/tauri.conf.json`, `src-tauri/Cargo.toml`, entrada do pacote Moku em `src-tauri/Cargo.lock`, `nix/versions.nix`, `packaging/moku/PKGBUILD`. O About usa `platformService.getVersion()`; sem versão hardcoded.
- Moku commit de preparação: `ec582d6fda1347aca4c7f9a31cb616e6e88227d7`, parent `bb59c3c98650aa377724afb535de22fac7e7b93a`. Tsunagu commit documental de sincronização: `724a732cf1d997df7213d1885c3ebcc4d03efd24`, parent `e9d35a4854f91589231f5af02ee9722105c2401e`; sem mudanças funcionais do backend.
- A versão `0.17.2` foi consumida porque um Setup foi efetivamente criado. Qualquer rebuild exige novo PATCH; próximo candidato `0.17.3`.

### CI e workflow de empacotamento

- Moku Desktop Validation run `52924748717`, SHA `ec582d6fda1347aca4c7f9a31cb616e6e88227d7`, job `163853064825`: success; Svelte/TypeScript sem erros (41 warnings em 14 arquivos), i18n passou, testes `622` / `622` passaram, build frontend de produção passou.
- Windows Rust Validation run `52924748716`, mesmo SHA, job `163853064503`: success; `13 passed; 0 failed`.
- Tsunagu CI run `52856369118`, SHA `296015172b9d55404c51c20244ed03c43e743aa2`: success (evento pull_request).
- Windows Test Installer run `52924743080`, SHA `ec582d6fda1347aca4c7f9a31cb616e6e88227d7`: success. Etapas passaram: pinagem/checkout de Moku e Tsunagu; CI exato Moku/Tsunagu; instalação de toolchains; `pnpm install --frozen-lockfile`; build Go do backend Tsunagu; Gradle `shadowJar -x test`; `jlink` e verificação do runtime Java; validação dos componentes staged; Tauri Windows x64 NSIS build; conferência de versões, manifesto e SHA-256; validação do payload; upload do artefato.

### Artefato e verificação independente

- Artifact id `18314685385`, nome `Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7`, ZIP `124824872` bytes, SHA-256 `ebdae4a47bed5b476cb930c35cccf27fb2e43a68143af3455833fc8f4cdeefb9`; retenção até 14/01/2027 07:55 UTC.
- Conteúdo do ZIP validado: exatamente `BUILD-MANIFEST.txt`, `Moku-Test_0.17.2_x64-setup.exe`, `Moku-Test_0.17.2_x64-setup.exe.sha256`.
- Setup: `Moku-Test_0.17.2_x64-setup.exe`, `125088147` bytes.
- SHA-256 no manifesto e sidecar: `b0e4f4dc3847c39abdb3bab6753992f5d7a9ea5edb76b788fd6ac816a7f995c3`. Recalculado independentemente após extração para `/mnt/data/Moku-Test_0.17.2_x64-setup.exe`; resultado idêntico.
- SHA-256 independente do ZIP materializado em `/mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip`: `ebdae4a47bed5b476cb930c35cccf27fb2e43a68143af3455833fc8f4cdeefb9`, coincide com o digest do artifact informado pelo GitHub.
- Comandos de inspeção executados:
  - `unzip -l /mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip` — confirmou os três arquivos esperados.
  - `unzip -p /mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip BUILD-MANIFEST.txt` — manifesto confere versão, SHAs, runs, nome e hash.
  - `unzip -p /mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip Moku-Test_0.17.2_x64-setup.exe.sha256` — sidecar contém o hash esperado.
  - `unzip -p /mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip Moku-Test_0.17.2_x64-setup.exe > /mnt/data/Moku-Test_0.17.2_x64-setup.exe` — extraiu o Setup.
  - `sha256sum /mnt/data/Moku-Test-Windows-x64-ec582d6fda1347aca4c7f9a31cb616e6e88227d7.zip` e `sha256sum /mnt/data/Moku-Test_0.17.2_x64-setup.exe` — hashes independentes iguais ao artifact digest e sidecar.
  - `stat -c '%n %s bytes' /mnt/data/Moku-Test_0.17.2_x64-setup.exe` — `125088147` bytes.
- Não foram executados testes locais `pnpm check`, `pnpm test`, `cargo test` nem testes visuais no computador do usuário nesta etapa; as validações automatizadas ocorreram nos workflows citados.
- Nenhuma release/tag foi publicada; nenhum dado local, banco, backup, extensão de terceiros, upstream, `main` ou branch estável foi alterado. PR #2 permanece draft e sem merge.

### Estado final e próximo passo

- Artefato: gerado; manifesto validado; conteúdo do ZIP confirmado; SHA-256 independentemente verificado.
- Leitor: **não declarado corrigido**. O Setup precisa de validação manual: Long Strip com 4+ capítulos, auto-append, trim repetido, rolagem reversa durante carregamento/trim, sequência sem páginas repetidas, capítulo diferente começa na página 1, retomada do mesmo capítulo e rodapé em janela redimensionada/restaurada com `readerContainerized`.
- Somente depois do aceite funcional do leitor iniciar as melhorias de extensões aprovadas em `docs/UPSTREAM_017_USER_ACCEPTANCE_2026-12-30.md`. Pesquisa Global continua fora do escopo.


## Commits que registram o candidato 0.17.2 e a conferência documental — 31/12/2026

- Moku commit de documentação do candidato/artefato: `7783f5aa731882481ecb31d6b3468418b08bbf25`, parent `ec582d6fda1347aca4c7f9a31cb616e6e88227d7`.
- Tsunagu espelho documental correspondente: `149d77ac2b0b7fc9ffa9fa55cd9d96cb5fe22952`, parent `724a732cf1d997df7213d1885c3ebcc4d03efd24`.
- Os dois commits atualizaram as mesmas seis cópias compartilhadas: `CURRENT_HANDOFF.md`, `PROJECT_READINESS_MATRIX.md`, `USER_FEEDBACK_AND_REMEDIATION_PLAN.md`, `docs/READER_NAVIGATION_REGRESSION_2026-12-30.md`, `docs/UPSTREAM_017_INTEGRATION_REVIEW_2026-12-30.md` e `docs/EXECUTION_LOG.md`. Os blobs Git foram conferidos iguais após o push.
- `docs/BUILD_VERSIONING_POLICY.md` permanece canônico somente no Moku e foi atualizado no commit Moku `7783f5aa731882481ecb31d6b3468418b08bbf25` com a linha do Setup 0.17.2, SHA e situação consumida/aguardando aceite. `DOCUMENTATION_INDEX.md` não precisou de atualização: nenhum Markdown foi criado, renomeado ou removido.
