# Império Bárbaro CRM

Site da comunidade e painel privado para os líderes dos clãs. Go serve a API e a interface Vue no mesmo contêiner. A produção usa Oracle Cloud, Caddy com HTTPS e SQLite em volume Docker.

- Site público: https://imperiobarbaro.com.br
- Painel: https://dashboard.imperiobarbaro.com.br
- [Deploy e atualizações automáticas](README-ORACLE.md)

## Rodar localmente

```bash
cp .env.example .env
docker compose up --build -d
```

Preencha `.env` antes de iniciar e abra http://localhost:2025.

| Variável | Uso |
| --- | --- |
| `CLASH_API_TOKEN` | Token criado em https://developer.clashofclans.com com o IP público do servidor autorizado |
| `CLAN_TAG1`, `CLAN_TAG2`, `CLAN_TAG3` | Tags dos clãs. Sem `CLAN_TAG3`, o padrão é `2CJR2VL8R`. Um valor vazio desativa as consultas à API para aquele clã. |
| `APP_USERNAME`, `APP_PASSWORD` | Login compartilhado dos líderes; senha privada com pelo menos 16 caracteres |
| `CONTACTS_PASSWORD` | Senha dos contatos, diferente da principal e com pelo menos 16 caracteres |
| `COMS_C1`, `COMS_C2`, `COMS_C3` | Senha de comunicados de cada clã. Use pelo menos 16 caracteres e um valor diferente para cada clã e das outras senhas do aplicativo. |
| `LEADERSHIP`, `RULES_PASS` | Senhas dos editores de liderança e regras, respectivamente. Use pelo menos 16 caracteres e valores diferentes das outras senhas do aplicativo. |
| `NOTIFICATIONS_PASSWORD` | Senha exclusiva dos avisos personalizados, mínimo 16 caracteres e diferente de APP_PASSWORD. Sem ela, os avisos personalizados ficam bloqueados |
| `SUPER_NOTIFICATIONS_PASSWORD` | Senha para liberar um intervalo antes de uma hora, mínimo 16 caracteres e diferente de APP_PASSWORD. Sem ela, a liberação fica bloqueada |
| `PORT` | Porta do servidor; padrão `2025` |
| `DATABASE_PATH` | Caminho do SQLite; no Docker, `/data/clan.db` |
| `DATABASE_URL` | PostgreSQL opcional; quando definido, substitui o SQLite |

O token e as senhas ficam no servidor. Não comite arquivos de ambiente, bancos ou backups. `docker compose down -v` apaga o volume do banco.

## Funcionalidades

- Visão geral com pendências de raids, guerra e CWL: verde para ataques concluídos, vermelho para pendentes e cinza para ausência de escalação ou dados.
- Guerra atual, rodadas da CWL e visão de toda a temporada, com exportação CSV.
- Histórico de até 52 fins de semana de raids e relatórios em texto e CSV. A lista de membros é capturada na primeira sincronização; fins de semana antigos podem não refletir a composição histórica do clã.
- Jogos do clã com pontos observados por membro, metas por cargo, filtros de participação e exportação CSV. A coleta continua no servidor com o painel fechado.
- Mensagens coletivas ou individuais para copiar no WhatsApp, incluindo filtros de zero e um ataque na guerra. O aplicativo não envia mensagens automaticamente.
- Contatos por pessoa, com até 20 contas nos clãs da comunidade e links para WhatsApp. A área exige a segunda senha, bloqueia ao sair ou ocultar a aba e expira em dez minutos.
- Liderança editável no painel, publicada no site com cargos, responsáveis e vagas.
- Regras públicas editáveis, com links externos opcionais para regulamentos e links por tópico, como `https://imperiobarbaro.com.br/#regras-principal-guerras`.
- Interface em português, responsiva e instalável como PWA.

O site público não contém links para o painel. O painel continua com a autenticação existente. O acesso dos líderes é compartilhado; não há contas individuais ou autenticação multifator.

## App dos membros e comunicados

Compartilhe `https://imperiobarbaro.com.br/instalar` com novos membros. O app abre em `/app`, recebe notificações Web Push e mostra os últimos 10 comunicados de cada clã. A página pública também oferece o link de instalação. O painel mantém sua autenticação e tem a seção **Comunicados**.

- As cinco mensagens prontas cobrem guerra com zero ataques, segundo ataque da guerra, raids, jogos do clã e CWL (um ataque por rodada). Em **Meus clãs**, marque um ou mais clãs para receber os avisos das suas contas. Inscrições antigas recebem todos os clãs até a primeira alteração. O título e o texto identificam o clã. O texto de guerra indica a quem se aplica.
- Em **Comunicados**, o alcance conta uma inscrição em cada clã selecionado pelo aparelho. Em **Visão geral**, a comunidade conta cada inscrição uma vez e mostra quantas foram confirmadas como apps instalados. Uma instalação é confirmada quando o navegador sinaliza a instalação ou quando o app abre em modo independente com avisos ativos.
- Os avisos prontos só ficam disponíveis durante o evento correspondente. Guerra exige uma guerra normal em andamento com dois ataques por membro; o segundo ataque também exige 12 horas completas desde o início. Raids exige um fim de semana em andamento confirmado pela API. CWL exige uma rodada em batalha do próprio clã, com horário confirmado. Jogos do clã segue o início e o término configurados para a edição. Preparação, encerramento e dados indisponíveis mantêm o botão bloqueado. O servidor confere novamente antes de criar o envio; liberar o intervalo não ignora essas condições. O aviso personalizado continua disponível conforme suas senhas e seu intervalo.
- Cada botão, incluindo o personalizado, tem intervalo de uma hora por clã, aplicado no banco e compartilhado entre líderes, abas e reinícios. Sem inscritos, o envio não consome o intervalo.
- O histórico mantém os 10 comunicados mais recentes por clã. Ao publicar, ao iniciar o servidor e a cada rodada da fila, avisos excedentes e seus registros de entrega são apagados do banco. Envios pendentes ou em processamento são preservados até terminar ou expirar. As inscrições, chaves VAPID e intervalos de envio continuam preservados; apagar o histórico não libera um novo envio antes de uma hora. Essa limpeza não remove notificações já exibidas nos celulares nem apaga cópias dos backups.
- A senha do clã libera seus envios, histórico e gerenciamento de intervalos. Se a senha estiver vazia, a área permanece bloqueada. O aviso personalizado também exige `NOTIFICATIONS_PASSWORD`, e a liberação antecipada do intervalo exige `SUPER_NOTIFICATIONS_PASSWORD`. As sessões expiram em dez minutos e bloqueiam ao ocultar o painel. Cada senha tem limite de tentativas e usa PBKDF2-HMAC-SHA256 com salt próprio. Em PostgreSQL, a tabela `vault_salts` mantém os salts entre instâncias e reinícios. O próximo envio após uma liberação reinicia a hora e segue a regra das 12 horas de guerra.
- A ativação inclui todas as categorias. No Android compatível, o botão de instalação só é oferecido após a permissão e a inscrição no servidor. No iPhone/iPad é obrigatório adicionar à tela inicial primeiro e ativar os avisos ao abrir pelo ícone. O navegador pode oferecer sua própria instalação fora desse fluxo.
- Web Push usa `Urgency: high`, pede som e destaque quando suportados e respeita as configurações do aparelho. A inscrição confirma a configuração do dispositivo. A aceitação do push pelo serviço e a leitura do aviso são etapas independentes.

O botão “Testar aviso neste celular” envia um push real pelo servidor, com o mesmo formato e prioridade dos comunicados. Ele exige a inscrição ativa e seu segredo, atinge somente aquele aparelho, permite um teste por minuto e não altera o histórico nem o intervalo dos comunicados. A tabela temporária `push_test_limits` é limpa automaticamente. Em **Comunicados**, o líder pode ativar os avisos no navegador do painel para receber uma cópia dos próprios envios. Após publicar, **Ver aviso no app** abre o comunicado mesmo sem permissão de push.

As chaves VAPID são criadas automaticamente e persistidas na tabela `push_keys`; preserve o banco e os backups para manter as inscrições. Não é necessária conta Firebase ou loja de aplicativos. As tabelas `push_subscriptions`, `announcements`, `announcement_cooldowns` e `push_jobs` armazenam inscrições, histórico, intervalos e fila. O servidor tenta a entrega a cada dez segundos, com até seis tentativas e validade de uma hora; remove inscrições expiradas (404/410). Os contadores do painel distinguem fila, aceitação pelo serviço e falhas. A fila requer o processo Go permanente da implantação Oracle; um ambiente que suspende o processo precisa de um worker equivalente.

As únicas rotas públicas de notificações são `GET /api/push/config`, `GET /api/push/announcements`, `POST /api/push/subscription`, `POST /api/push/subscription/restore`, `DELETE /api/push/subscription` e `POST /api/push/test`. Gravações exigem origem correspondente, JSON e o cabeçalho de proteção. Para recuperar os clãs selecionados, o app apresenta o endpoint e ambas as chaves da própria inscrição. Não há listagem pública de inscrições nem consulta apenas pelo endpoint. Endpoints de inscrição são restritos aos serviços de push conhecidos para impedir requisições a hosts arbitrários. Os comunicados publicados são públicos por clã, sem telefones ou dados disciplinares. O exportador legado SQLite→PostgreSQL cobre contatos e raids. Para migrar o app com inscrições, preserve também as tabelas de push, especialmente as chaves VAPID.

Ao reabrir, o PWA consulta a permissão e recupera os clãs associados à inscrição no servidor. Se o navegador exigir um toque para renovar uma inscrição ausente, oferece “Reconectar avisos”. Uma cópia local da seleção ajuda a recuperar os clãs se o navegador gerar uma nova inscrição. O histórico abre mesmo sem permissão de push e mostra os últimos dez comunicados de cada clã selecionado. Ao receber um aviso com o app aberto, o service worker atualiza o histórico. O cache offline usa apenas arquivos públicos do app. Ao atualizar um cache anterior, as telas `/app` e `/instalar` são recarregadas uma vez, preservando as inscrições.

Os ícones PNG são derivados do escudo existente. Para regenerar: `python3 scripts/generate-app-icons.py`.

## Cache e segurança

O cache da API dura cinco minutos para membros, um minuto para guerra/CWL e quinze minutos para raids. Consultas simultâneas compartilham a mesma chamada, e respostas 429 respeitam `Retry-After`. Sincronizar reutiliza os dados em cache dentro desses prazos. O acompanhamento de membros e Jogos do clã continua no servidor a cada quinze minutos.

O painel exige HTTPS em produção, limita tentativas de login e rejeita gravações de outras origens. Contatos usam uma sessão separada; essa proteção não criptografa o banco nem seus backups. O contêiner roda sem privilégios adicionais e persiste dados somente no volume.

## Jogos do clã

A aba **Jogos do clã** acompanha cada edição mensal separadamente para cada clã. O servidor consulta os perfis dos jogadores a cada quinze minutos e calcula a diferença do contador cumulativo **Games Champion**. **Sincronizar jogos** solicita uma coleta pelo painel; consultas dentro do prazo do cache reutilizam a resposta disponível. O histórico e as referências iniciais ficam no banco, preservados após reinícios.

Inicie a coleta antes dos jogos para registrar a referência de cada membro. Quem aparece pela primeira vez durante o evento tem somente os pontos observados desde essa primeira consulta, marcados como parciais. Uma referência ausente, falha de consulta, contador inconsistente ou mudança de vínculo com o clã fica **A conferir**, sem ser interpretada como zero confirmado. Pontos pessoais podem pertencer a outro clã e registros a conferir não entram no total atribuído ao clã. Desafios iniciados sem pontos concluídos não são identificados.

O contador **Games Champion** pode incluir o valor inteiro do último desafio. Se a diferença for 10.100 e o limite for 10.000, o painel contabiliza até 10.000 para o clã e preserva os 10.100 observados. A tabela e o CSV separam esses valores. Como precaução do painel, excedentes de 1.500 pontos ou mais ficam para conferência. Essa margem é um critério de revisão local. A API consultada fornece o contador acumulado, sem detalhar os desafios individuais.

O resumo de pontos observados considera as contas presentes na última coleta e inclui pontuações parciais. Os filtros **Com aumento observado** e **Sem aumento observado** incluem esses registros. A ausência de aumento desde a coleta não comprova ausência de participação no evento inteiro.

A tabela abre com os membros atuais. Quem saiu permanece disponível pelo filtro **Fora do clã na última coleta**. O servidor deixa de consultar esses perfis e os exclui dos alertas e do indicador **A conferir**. Se o jogador voltar durante o evento, a coleta recomeça e o vínculo precisa de conferência. Resultados já finalizados são preservados.

Novas edições começam com limite individual de 10.000 pontos, metas de 4.000 por cargo e meta de 50.000 para o clã. A configuração salva de cada edição tem prioridade. As datas iniciais seguem o calendário habitual, do dia 22 às 08:00 UTC ao dia 28 às 08:00 UTC. Confira o calendário no jogo antes do evento. Em **Datas e metas desta edição**, a liderança pode ajustar as metas e o limite mesmo com os jogos em andamento. As datas ficam bloqueadas após o início. Salvar as metas não altera o regulamento público.

O encerramento precisa de uma consulta posterior ao término e de um intervalo de dez minutos para a atualização dos contadores. Sem uma coleta final válida, os registros continuam provisórios. Edições antigas sem referências salvas não podem ser reconstruídas, e consultas de uma nova edição não são somadas à anterior. A tela mantém membros que saíram para conferência e não gera avisos ou punições automaticamente.

## Desenvolvimento e testes

```bash
cd web
npm ci
npm test
npm run build
cd ..
python3 -m unittest discover -s scripts -p '*_test.py' -v
go mod tidy
go test -race ./...
go build ./...
```

Os testes de PostgreSQL usam `TEST_DATABASE_URL`; o workflow de CI já fornece um banco descartável. Para trabalhar na interface, execute `npm run dev` em `web/`.

## Regras, avisos e punições

Desbloqueie **Liderança** ou **Regras** com a senha da respectiva aba. A sessão de edição expira em dez minutos e bloqueia ao trocar de aba. Em **Regras**, edite textos, tópicos, resumos dos clãs e links HTTPS dos regulamentos. Salvar publica diretamente no site. Cada tópico mantém seu link até ser removido.

Em **Avisos e punições**, registre ocorrências manualmente, informe justificativas e remova entradas das listas. Os avisos têm cinco setores: Jogos, Capital, Guerras, Treinamento e Geral. Os registros antigos de Replays passam a aparecer como Treinamento, preservando o histórico. O grau é calculado pelos avisos ativos: grau 1 = advertência; grau 2 = fora de duas guerras ou perda de cargo; grau 3 = reincidência; grau 4 = expulsão, somente ao acumular quatro avisos no mesmo setor, incluindo Geral, ou ao menos um em cada um dos cinco setores. Avisos de setores diferentes se somam, mas um aviso em cada um de apenas quatro setores não autoriza expulsão. A API valida os requisitos ao registrar uma punição ativa; a liderança escolhe e executa a medida no jogo. Decisões já registradas ficam preservadas. O resumo também aparece em **Visão geral**.

Os avisos expiram após 30 dias sem reincidência, contados a partir da confirmação do aviso como ativo. Um novo aviso confirmado, em qualquer setor, reinicia o prazo de todos os avisos ainda ativos do membro, somente naquele clã. Avisos já expirados não são reativados. Registros a conferir, justificados, encerrados e removidos não contam e não prolongam o prazo. A expiração é calculada na consulta e mantém o histórico. Avisos automáticos de guerra/CWL pertencem a Guerras e raids pertencem a Capital. Avisos manuais antigos sem setor ficam a conferir até sua classificação.

Em **Membros**, ordene por troféus ou cargo, nos dois sentidos. A hierarquia é Líder, Colíder, Ancião e Membro; empates de cargo usam troféus decrescentes. A exportação CSV acompanha a ordem exibida.

A consulta automática é opcional por clã e roda no servidor a cada quinze minutos, mesmo com o painel fechado. Ela considera somente zero ataques de jogadores escalados em guerras/CWL encerradas. Nas raids, qualquer ataque disponível não usado (inclusive bônus explicitamente liberado) gera ocorrência a conferir, sem virar aviso ativo antes da revisão de elegibilidade; membros ausentes dos ataques só são identificados quando há uma lista capturada durante o evento. A primeira consulta cobre os últimos sete dias ainda disponíveis na API. A API precisa confirmar o estado encerrado e um horário de término já passado, numa resposta obtida após o evento. Escalações e totais incompletos ou divergentes não são interpretados como zero. Reservas e ataques parciais em guerra/CWL não geram avisos nem cobranças de justificativa. A conferência atualiza contagens de ocorrências automáticas ainda não revisadas e encerra registros quando os ataques finais comprovam que a cobrança não se aplica. Decisões já alteradas pela liderança ficam preservadas; divergências são sinalizadas para conferência. Remover uma ocorrência impede sua recriação na sincronização. Mensagens podem ser copiadas; não há envio automático ou expulsão pelo aplicativo.
