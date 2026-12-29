# Recuperação a partir da versão aprovada — 29/12/2026

## Regra de base

Esta branch foi criada diretamente a partir da versão aprovada pelo usuário e não a partir do HEAD mais recente.

- Moku Test #28: Moku `cf6d60f6fa3a2587f6b617ecace6433f65138837`; Tsunagu `2b49df858754d14a38e9929ca5cd04e9eaa09d40`.
- Moku recovery branch: `recovery/approved-28-port-extensions-reader-20261229`.
- Tsunagu recovery branch: `recovery/approved-28-port-extensions-reader-20261229`.
- As branches antigas `work/windows-desktop` permanecem preservadas e não foram resetadas.

A regra está agora registrada como obrigatória no `PROJECT_CONTEXT.md` compartilhado pelos dois repositórios: #28 é a base técnica, e versões posteriores são somente fontes de patches seletivos.

## Mudanças reaproveitadas no Moku

- Interface de gerenciamento de extensões, cartões e biblioteca por extensão, usando as fontes persistidas da obra para agrupar variantes corretamente.
- Listagem de obras associadas a fontes removidas/indisponíveis para que continuem acessíveis à migração.
- Políticas/filtros de saúde de extensões e regras para atualização de índices.
- Fluxo de migração com seleção de múltiplas fontes, revisão e preservação de snapshots independentes para buscas de migração.
- Correções de retomada exata do capítulo salvo quando a variante ativa é diferente, protegendo o comportamento da Home e das rotas de leitura.
- Correções do leitor para mapeamento de páginas/spreads, gestos stale, virada, Chapter Picker e estabilidade do Long Strip durante decodificação/reflow.
- Diagnósticos numéricos de seek e seleção de capítulo, sem persistir IDs, nomes ou texto do conteúdo.
- Adaptação explícita das ações Install/Update/Uninstall ao contrato GraphQL da #28: UI trabalha com ID da linha; a fronteira do adapter envia o `packageName` exigido pelo backend aprovado.
- A API de capítulos consulta uma linha `MediaSource` persistida por ID para que capítulos de uma fonte indisponível possam ser carregados sem fallback para outra variante.

## Mudanças reaproveitadas no Tsunagu

- Rota interna para listar capítulos pela linha persistida de `MediaSource`, validando que a fonte pertence à obra pedida.
- Testes que verificam source row válida, extensão removida, isolamento dos capítulos e rejeição de vazamento entre obras.
- A implementação usa queries/tabelas já existentes na #28. Nenhuma migration foi adicionada ou aplicada.

## Deliberadamente não importado

- O HEAD completo de `work/windows-desktop` e suas centenas de commits.
- HomeHighlights/rotação e outras alterações de Home posteriores à #28.
- Migrations de identidade composta, alterações destrutivas de schema e Sync V2.
- Ciclo de vida atômico de instalação/atualização de extensões que depende dos contratos e migrations mais recentes. Esse trabalho continua preservado na branch histórica para análise/backport separado; não deve ser descartado nem copiado parcialmente sem os seus requisitos de backend.
- Qualquer mudança sem compatibilidade demonstrada com os contratos de instalação e dados da #28.

## Estado e validação

- A branch Moku é derivada do commit aprovado #28 e mantém os componentes visuais centrais de Home da #28; Home não foi redesenhada. Somente a lógica de retomada por variante foi adaptada. Ainda é necessária validação visual no Windows, inclusive para confirmar que a Home abre e que o ActivityHeatmap continua com o comportamento esperado.
- A branch Tsunagu é derivada do pin de backend do #28 e contém apenas a rota de capítulos por source row nesta rodada.
- PRs de validação em rascunho: Moku #1 e Tsunagu #6. Não fazer merge. Nenhum CI/check run foi reportado pelo GitHub na última consulta; não declarar build ou testes como aprovados.
- Esta recuperação ainda não é um instalador Moku Test. Não instalar em perfil de usuário até o CI/build e a revisão visual no Windows passarem.

## Proteções

Nenhum banco real, backup, dados do usuário ou dados originais do Suwayomi foi alterado. Nenhum commit foi feito em `main` ou upstream. Não houve reset destrutivo, force-push ou merge das branches de trabalho.

**Próxima sequência:** concluir revisão estática de compatibilidade, obter validação automatizada dos dois SHAs de recuperação, corrigir regressões encontradas, então gerar um Setup Windows isolado e validar Home, extensões e leitor no perfil Moku Test.


## CI e build Windows — atualização de 29/12/2026

Tsunagu CI run 52629232931 passed on recovery branch head 327c10ae99fdc9a7607e959108fb42306546dcef: backend and sandbox jobs succeeded. The code is based on approved #28 pin 2b49df858754d14a38e9929ca5cd04e9eaa09d40 and adds a stored MediaSource-row chapter lookup without any schema migration. Moku Windows Test Installer run 52630873403 checked out this recovery branch and compiled its Go backend successfully; sandbox JAR, Tauri/NSIS build and artifact verification remained pending at the last check.

A Home continua derivada visualmente da #28, mas ainda requer inspeção manual no Windows. Não declarar aceite visual apenas por testes automatizados.
