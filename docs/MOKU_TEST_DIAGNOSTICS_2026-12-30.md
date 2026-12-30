# Moku Test — diagnóstico da sessão e requisitos de telemetria (30/12/2026)

**Escopo:** análise do Session Performance Measurements JSON schemaVersion 3, do Backend Log fornecido em 30/12/2026 e das observações manuais posteriores. Este documento registra evidências e requisitos; não afirma que as causas dos bugs foram encontradas.

## 1. Resumo executivo

A telemetria atual não permite explicar o retrocesso de páginas em Long Strip nem a irregularidade visual percebida durante a rolagem da Biblioteca.

- O JSON contém dois eventos de seek, mas nenhum timeline de scroll, troca de página, captura/restauração de âncora ou ciclo de carregamento/decode de imagem do leitor.
- O JSON contém somente dois intervalos de frame da Biblioteca (277,8 ms e 189,7 ms, ambos parciais), sem contexto sobre virtualização, cartões montados, imagens, reflow ou posição de um item de referência.
- O Backend Log ajuda a investigar startup, chamadas de fonte, capítulos, páginas, erros HTTP/TLS, cache e identidade de extensão. Sozinho, não explica frame drops, alterações de layout ou saltos de posição do WebView.
- A próxima telemetria deve correlacionar frontend e backend por sessão e request ID, sem registrar URLs completas, cookies, tokens ou conteúdo protegido.

## 2. JSON de desempenho recebido

Metadados: schemaVersion 3, generatedAt 2026-12-30T09:12:52.629Z, totalRequests 582, failedRequests 16.

### 2.1 Requisições e latência

- PopularManga: 152 requisições, 16 falhas; média aproximada de 1.002 ms, máximo de 5.173 ms.
- Comic Fury (PT-BR) / popular: quatro tentativas e quatro falhas. Não há evidência suficiente para atribuir a esse subconjunto todas as 16 falhas agregadas.
- Chapter: 24 requisições, zero falhas contabilizadas.
- Chapters: 24 requisições, zero falhas contabilizadas.
- ResumePoint: 23 requisições, zero falhas contabilizadas.
- ResolveMediaEntry: 24 requisições, zero falhas contabilizadas; média aproximada de 1.443 ms.
- RecordReadingSession: 19 requisições, zero falhas contabilizadas; média aproximada de 1.089 ms.
- UpdateReadingProgress: 18 requisições, zero falhas contabilizadas; média aproximada de 2.095 ms.
- Library: sete requisições, zero falhas contabilizadas; média aproximada de 11.935 ms e máximo de 16.762 ms. Amostras library.load ficaram aproximadamente entre 11,6 e 12,7 segundos; o estágio auxiliar foi pequeno em comparação.

Uma resposta vazia ou um inventário de páginas vazio pode ser contabilizado como sucesso HTTP/GraphQL e ainda assim produzir a mensagem de que o capítulo não tem páginas. O contador de falhas, isoladamente, não distingue sucesso com zero itens, not found, source unavailable, cancelamento, resposta obsoleta ou erro de resolução de identidade.

### 2.2 Scroll da Biblioteca

Foram fornecidas apenas duas amostras library.scroll.frame_gap: 277,8 ms e 189,7 ms, ambas parciais.

Isso confirma intervalos grandes entre frames naquela sessão, mas não mostra o que aconteceu no mesmo instante. Não permite distinguir montagem de cartões, decode de capas, reflow, atualização da janela virtualizada, long task, coleta de lixo ou alteração inesperada da posição do item visível.

### 2.3 Interações do leitor

O array readerInteractions contém somente duas entradas, ambas kind=seek, style=longstrip, acionadas por mouse. Os destinos foram os slots 47 e 44.

O campo pageAfter foi coletado imediatamente depois de solicitar a navegação assíncrona. Portanto, repetir o valor de pageBefore nesse campo não demonstra falha no seek. Esses eventos não representam a rolagem contínua do leitor.

**Ausências relevantes no JSON:** não há sequência de scroll do leitor, transições de página física, geometria da linha de leitura, lifecycle de imagens, eventos de âncora, anexação de próximo capítulo, motivos de scroll programático, nem timeline correlacionada da virtualização da Biblioteca.

## 3. Backend Log recebido

### 3.1 Inicialização e identidade da sessão

- Tsunagu 0.6.0-test iniciou e abriu a base de dados; as 46 migrations bundled foram verificadas e o schema ficou pronto em aproximadamente 457 ms.
- O sandbox indexou 110 arquivos de runtime e informou zero falhas nessa etapa.
- O log não contém o Build SHA de Moku nem um identificador comum de sessão que permita provar a correspondência exata com o JSON.
- O working directory era C:\Users\Yago\AppData\Local\Moku Testx, enquanto o diretório de dados continuava sendo o perfil Moku Test. Isso pode ser uma pasta de execução renomeada/dedicada; não foi provado que seja erro. Deve ser incluído como contexto de build/perfil nos próximos diagnósticos.
- Os horários de geração do JSON e do início do Backend Log não foram comprovados como o mesmo instante de captura. Correlacioná-los com cautela.

### 3.2 Variantes de idioma

O backend registrou variantes explícitas pt-BR para:

- Manga Ball: package eu.kanade.tachiyomi.extension.all.mangaball, source ID 35546023386335815.
- XCOMIC: package eu.kanade.tachiyomi.extension.all.xcomic, source ID 1660243857802336382.

Isso demonstra que o registry identificou variantes PT-BR dessas extensões. Não demonstra que cada obra antiga da Biblioteca esteja ligada ao MediaSource/Source ID correto, nem que o capítulo salvo tenha a mesma identidade do resultado encontrado diretamente na fonte.

### 3.3 Kagane

O log registra:

extension_source_variants_startup status=unavailable extension_id=1840 package=eu.kanade.tachiyomi.extension.all.kagane reason=missing-local-extension-jar

O resumo de startup foi installed=76 inspected=75 persisted=75 skipped=1 failed=0.

Observação do usuário: procurou Kagane na interface de extensões e não conseguiu encontrá-la; suspeita que a extensão possa ter desaparecido do repositório. Não foi comprovado que o repositório a removeu. O registro de startup pode representar metadado persistido sem JAR local, extensão já não listada na UI ou outra divergência de inventário. O usuário pretende removê-la, mas não conseguiu localizá-la. Nenhuma remoção foi executada nem autorizada nesta etapa. Investigar a diferença entre catálogo remoto, registro instalado persistido, binário local e lista exibida na UI antes de limpar qualquer registro.

### 3.4 Home e navegação

O log contém duas rejeições não tratadas com:

WEBVIEW_ERROR source=unhandledrejection route=/ message=https://svelte.dev/e/kit/navigation_route_missing

Também contém quatro mensagens:

[moku:webview] Home.Root render failed: {"status":500}

Isso comprova que o mecanismo de diagnóstico registrou falhas de navegação/renderização na rota /. Não comprova uma falha persistente ou um defeito visível durante todo o uso da Home. Depois de consultar o log, o usuário testou os botões e a navegação da Home e relatou que tudo funcionava normalmente, sem perceber erro visual.

Classificação atual: anomalia registrada, mas não reproduzida pelo usuário; manter em observação. A telemetria precisa registrar a rota de destino (somente pathname, sem query/credenciais), a rota atual, o ponto de chamada e a stack útil para identificar qual navegação foi rejeitada. Não tratar a Home como quebrada sem nova evidência.

### 3.5 Erros de capas

Foram observados exemplos de:

- HTTP 403 em URLs servidas por mangabr-p.b-cdn.net.
- HTTP 404 em imagens de hentaiteca.net.
- Erros DNS (no such host) em alguns hosts de imagem.
- O proxy de capas converteu algumas falhas de origem em HTTP 502.
- Também houve vários cache_hit em cover_local_path com salvamento bem-sucedido.

São falhas de disponibilidade/proveniência de imagens, não evidência de falha de capítulo ou do leitor. Não registrar nem expor URLs completas de capas no diagnóstico exportado.

### 3.6 Falha TLS de uma chamada de extensão

O sandbox registrou SOURCE_UNAVAILABLE com TLSV1_ALERT_UNRECOGNIZED_NAME. O trecho não identifica com segurança a extensão/fonte que originou a requisição. Não associar esse erro ao capítulo antigo sem correlacionar request ID, extensão, Source ID e capítulo.

## 4. Observações do usuário após consultar o log

- Home: usuário testou os botões e relatou funcionamento normal; não observou a falha descrita no log.
- Kagane: usuário não conseguiu encontrá-la na lista de extensões e não realizou remoção.
- Biblioteca: a queixa não é simplesmente scroll lento. Ao percorrer a Biblioteca, a apresentação visual fica estranha/irregular junto com a rolagem. É preciso observar o conteúdo virtualizado e a estabilidade dos cartões/posições visíveis, não apenas medir eventos scroll.
- Leitor: o problema prioritário continua sendo o retrocesso/oscilações de página durante a rolagem contínua, além de entradas antigas que podem não resolver páginas/capítulos mesmo quando a mesma fonte e obra funcionam no Suwayomi.

## 5. Requisitos para aprimorar a telemetria

### 5.1 Identidade e correlação comuns

Adicionar aos dois lados um diagnosticSessionId por sessão e registrar:

- Build SHA de Moku e pin/SHA de Tsunagu, versão do app, perfil lógico (sem caminho pessoal completo), plataforma, escala nativa, DPR, zoom e dimensões do viewport.
- Timestamp de parede e relógio monotônico para ordenar eventos dentro da sessão.
- requestId/trace ID que atravesse a chamada frontend → API Tsunagu → RPC sandbox quando aplicável.
- Marcadores de início/fim da captura e indicação de buffers truncados/drops.

O Backend Log e o JSON exportado devem compartilhar sessão e IDs de request. Não assumir que dois arquivos são da mesma sessão só porque foram fornecidos juntos.

### 5.2 Timeline do leitor — responsabilidade primária do JSON/frontend

Registrar eventos amostrados e transições significativas, não cada evento de roda/scroll em alta frequência:

- modo Single/Double/Long Strip, orientação/direção, capítulo e IDs internos necessários para correlacionar sem expor URL ou conteúdo;
- página física 1-based atual, página candidata/selecionada, slot/índice interno e origem da mudança (wheel/touch/keyboard/seek/programmatic/anchor restore/chapter transition);
- scrollTop, scrollHeight, clientHeight, linha de leitura e limites superior/inferior da página atual e vizinhas;
- captura/restauração de âncora: motivo, alvo, offset, posição antes/depois, duração, resultado e motivo de cancelamento/stale guard;
- lifecycle de imagem: request iniciado, resposta disponível, load, início/fim de decode, falha, dimensões naturais e mudança de geometria após decode; nunca incluir URL completa;
- carregamento e append de chunks/capítulos, resposta cancelada/obsoleta, alteração de layout, ResizeObserver e mudança do tamanho do conteúdo;
- estado antes/depois de scroll programático, aguardando a conclusão real da operação para registrar pageAfter — não capturá-lo imediatamente após disparar uma Promise.

Criar um timeline limitado e circular com sampling/throttling. Preservar todos os eventos de transição, erros, saltos anormais e long tasks; agregar eventos repetitivos. Medir o custo da própria instrumentação.

### 5.3 Timeline da Biblioteca — responsabilidade primária do JSON/frontend

Registrar, com baixo overhead:

- modo Grade/Lista, ordenação/filtro se relevante, total de itens, quantidade visível e intervalo virtualizado (start/end);
- número de cartões montados/desmontados, chaves estáveis anonimizadas dos itens visíveis, geometria/posição do cartão âncora e posição do viewport;
- scrollTop, scrollHeight, dimensões do viewport e delta entre amostras;
- alterações de altura/largura, reflow, ResizeObserver, mudanças de espaçamento/placeholder e altura do spacer virtual;
- imagens visíveis: aguardando/carregando/carregadas/decodificando/erro, duração do decode e alterações de tamanho que possam mover cartões;
- frame gap, long tasks, tempo de render/commit e churn de montagem de componentes, com timestamps correlacionados;
- detecção de salto inesperado do cartão âncora ou mudança abrupta da janela virtualizada, diferenciando movimento natural do scroll de reflow/reancoragem.

A telemetria deve investigar a sensação de conteúdo estranho enquanto a Biblioteca rola; não pressupor que a causa seja somente scrollTop ou a velocidade da roda.

### 5.4 Timeline de capítulos/páginas — responsabilidade compartilhada com backend

Para Chapter, Chapters, resolução de mídia e requisições de páginas, registrar:

- request/trace ID, IDs internos de mídia e capítulo, MediaSource ID, Source ID, extension ID e runtime ID;
- se a origem veio de resultado de busca atual, obra importada, inventário persistido ou retomada;
- início/fim de cada etapa (API, resolver, RPC, chamada da extensão), duração, status real, classificação do erro, cancelamento e retry;
- quantidade de capítulos/páginas recebidos, inclusive zero items, resposta nula, página vazia e sucesso parcial;
- decisão de resolver/ativar uma variante e motivo de rejeição por identidade ausente/ambígua.

Não gravar URL completa de capítulo ou página, query strings, cookies, headers de autenticação, tokens, corpo de resposta protegido ou conteúdo da obra. Usar IDs internos ou fingerprints estáveis não reversíveis quando necessário para comparar uma entrada importada com uma entrada adicionada diretamente.

### 5.5 Diagnósticos de navegação/Home

Quando goto ou navegação equivalente falhar, registrar rota atual, pathname de destino, componente/chamada de origem, tipo de erro e stack sanitizada. Remover query strings e credenciais. Correlacionar a rejeição com a ativação do svelte:boundary e informar se o fallback foi exibido/resetado. Como o usuário não observou falha na Home, manter como anomalia não reproduzida até novos dados.

### 5.6 Limites e privacidade

- Buffers limitados, ring buffer, sampling/throttling e agregação.
- Não registrar título da obra, URL integral, query string, cookies, tokens, senhas, headers de autenticação, conteúdo de páginas ou caminhos pessoais completos.
- Identificadores devem ser incluídos somente quando necessários para rastrear a resolução e devem ser estáveis/anônimos no arquivo exportado.
- Exportação deve mostrar se há eventos truncados, perdas por sampling ou se a captura começou depois da reprodução.
- A instrumentação não pode bloquear scroll, decodificação, carregamento, SQLite ou renderização.

## 6. Ordem de implementação proposta

1. Auditar o schema atual do JSON, o coletor de readerInteractions, o coletor library.scroll.frame_gap, o exportador e os pontos de log de capítulo/página em Tsunagu.
2. Definir contrato compartilhado de diagnosticSessionId e requestId, incluindo Build SHA e timestamps monotônicos.
3. Instrumentar primeiro a timeline de scroll/âncoras/imagens do leitor e adicionar testes para sequência de eventos e captura pós-Promise.
4. Instrumentar a estabilidade visual/virtualização/imagens da Biblioteca e adicionar testes para saltos de âncora, reflow e churn.
5. Correlacionar a resolução de capítulos/páginas no backend com MediaSource/Source/extension/runtime e testar classificação de vazio, erro, cancelamento e sucesso.
6. Melhorar diagnóstico de navegação da Home apenas como observabilidade, salvo se um caso visível for reproduzido.
7. Validar overhead, privacidade, truncamento e exportação; executar CI exata e só depois integrar em uma build de teste Windows.

**Nenhuma dessas melhorias de telemetria está implementada por este documento.** Nenhuma correção funcional, migration, remoção de extensão, alteração de dados do usuário/Suwayomi ou novo Setup foi executada nesta etapa documental.

## 7. Correção de precisão sobre artefato anterior

O histórico anterior menciona o artefato GitHub Actions 18208338092 e valores de SHA-256 do ZIP/Setup. A cópia local em /mnt/data não foi materializada/verificada naquela etapa, portanto links sandbox apresentados anteriormente não eram válidos e não devem ser reutilizados. A existência do artefato na metadata do GitHub não equivale à verificação local do arquivo. O log desta sessão também não contém Build SHA; não atribuir esta execução a um commit sem confirmação.
## Retificação técnica — relatório específico de scroll da Biblioteca (30/12/2026)

A inspeção do código Moku no baseline funcional 0b918d71342f5569372ca172387842106f5b6d31 identificou um coletor dedicado já existente. Portanto, a afirmação de que a Biblioteca não possui contexto de virtualização só se aplica ao **Session Performance Measurements JSON geral** fornecido; não se aplica ao relatório específico de scroll da Biblioteca.

### Coletor já existente

- Arquivo: src/lib/core/performance/libraryScrollDiagnostics.ts.
- Integração: src/lib/components/library/LibraryGrid.svelte.
- Exportação: src/lib/components/settings/sections/PerformanceSettings.svelte.
- Caminho na interface: Configurações → Desempenho → Scroll da Biblioteca → Download.
- O download gera moku-library-scroll-*.json e inclui libraryScroll + appPerformance no mesmo arquivo.
- Cada burst de scroll é capturado automaticamente e encerrado após 450 ms sem novo evento.
- O coletor mantém até 24 sessões, até 480 amostras de frame por sessão e até 120 amostras de timing de imagem.
- Amostra a cadência por requestAnimationFrame a cada 12 frames e sempre preserva frames com intervalo igual/superior a 24 ms.
- Registra scrollTop, delta/velocidade, range virtualizado start/end, quantidade de cartões renderizados, altura do viewport e scrollHeight.
- Registra histogramas/contagens de frame gap, alterações de direção, distância total, long tasks (50 ms ou mais) e timings de recursos de imagens: TTFB, transferência, tamanhos transferido/encoded/decoded, status HTTP e load/error.
- Atualizações de colunas, row pitch, viewport e scrollHeight são medidas por ResizeObserver, com leitura de layout agendada em requestAnimationFrame para evitar loop de ResizeObserver.

Esse arquivo dedicado não foi fornecido pelo usuário nesta sessão. Assim, não é possível avaliar ainda o que o coletor capturou durante a irregularidade visual relatada na Biblioteca. O próximo passo é analisar o arquivo específico antes de decidir mudanças no coletor.

### Lacunas ainda visíveis no código

O coletor existente não registra uma caixa/posição de um cartão âncora estável, identidade anônima do mesmo cartão entre amostras, nem uma timeline explícita do motivo de cada alteração de layout/reflow. Esses campos podem ser adicionados somente se o relatório exportado não for suficiente para localizar a oscilação.

### Diferença em relação ao leitor

No código de Reader, performanceMetrics.ts aceita ReaderSeekDiagnostic e ReaderChapterSelectionDiagnostic. PageView.measureScroll calcula e atualiza a página ativa em Long Strip, mas não envia uma timeline de scroll para o relatório. LongstripViewer captura/restaura âncoras e resolve/decodifica imagens de forma assíncrona, mas esses eventos não são registrados em uma timeline de diagnóstico. Essa é a lacuna primária para o próximo ciclo.

**Decisão atual:** não duplicar nem reescrever a instrumentação da Biblioteca antes de examinar o relatório dedicado. Priorizar desenho/testes de telemetria para scroll, página ativa, âncora e decode no leitor.
## Descoberta de implementação — por que Chapter pode ser sucesso GraphQL com zero páginas (30/12/2026)

A inspeção do Tsunagu no baseline 6db13ada751152436cd2832763a579683cdc2b2c confirmou o comportamento que explica a aparente contradição no JSON:

- backend/internal/sandbox/pagecache.go: GetPageURLs transforma uma resposta de sucesso da extensão com lista vazia em ErrNoPages; essa resposta vazia não é armazenada no cache.
- backend/internal/api/graph/schema.resolvers.go, chapterResolver.Pages: a resolução de páginas passa por titles.Try, que tenta a origem associada ao capítulo e as alternativas de mesma língua autorizadas.
- backend/internal/api/graph/chapter_pages.go: requireNonEmptyChapterPages converte lista vazia em sentinel errEmptyChapterPageList para a tentativa poder falhar e seguir para alternativa.
- Se todas as tentativas terminarem sem páginas, chapterResolver.Pages converte errEmptyChapterPageList em []string{}, nil. Portanto, o campo GraphQL Pages retorna vazio sem erro GraphQL. A operação Chapter pode ser contabilizada como sucesso mesmo que o leitor exiba a mensagem de que o capítulo não possui páginas.
- Se houver erro de fonte não classificado como lista vazia, o resolver retorna erro fetching page list; o caminho de erro fica distinto da lista vazia.
- A chave atual do cache de lista de páginas é composta por extensionID, sourceEntryID e sourceChapterID. O diagnóstico deve mostrar se houve cache hit/miss e registrar uma fingerprint não reversível desses IDs no trace, para comparar capítulo importado versus capítulo recém-adicionado sem expor os IDs/URLs brutos.

### Telemetria backend necessária nesse caminho

Registrar por tentativa de titles.Try, com request/trace ID:
1. media/chapter interno (hash/fingerprint anonimizada), MediaSource/Source ID, extension/runtime e identidade de entrada/capítulo (fingerprints).
2. Origem da resolução: obra importada, pesquisa direta, inventory local ou retomada, quando o chamador souber.
3. Candidato/ordem de tentativa e resultado: pages_count, empty, success, error class, timeout, cancelled ou stale; registrar também se o resultado veio do page cache.
4. Motivo do fallback para outra variante de mesma língua e motivo de encerramento da cadeia.
5. Duração por etapa (API → resolver → cache/sandbox RPC → chamada da extensão → resolução das páginas).

Não registrar URL completa, título, query strings, cookies, tokens, headers de autenticação nem conteúdo da página. Com essa diferenciação, um capítulo vazio não será confundido com uma chamada que falhou, e poderemos verificar se as obras antigas resolvem para a mesma identidade de origem que uma entrada nova.

Essa é uma explicação confirmada pelo código sobre a contabilização de sucesso/zero páginas; ainda não identifica qual entrada antiga do usuário está incorreta.

