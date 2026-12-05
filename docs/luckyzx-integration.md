# Integração da Luckyzx Private Build

Base revisada: commit `d5a4acea78b5e7c50b5d9f828850925c2db00f7ac4faeefeec684286b651305c`
de fxcatkkj/Luckyzx-Private-Build. O runtime continua usando a arquitetura e as
rotinas do Darner. Nenhum fork é oferecido no instalador. As referências
abaixo embasaram mudanças de comportamento usando a infraestrutura da base.

| Projeto revisado | Aplicação ou decisão |
| --- | --- |
| Mandy | Manter o perfil inicial com caminho de iluminação sem RT e separar as opções experimentais da instalação. Os módulos de D3D12, alocador e apresentação têm diferenças de ABI e de estado. Não foram transplantados. |
| ReVIctory | Usar o adaptador selecionado em todas as fases e validar o Shader Model antes da pré-compilação. Os atalhos Wave32 do ReVIctory dependem do emissor desse fork. Luckyzx usa a seleção de largura de onda existente do Darner com NVIDIA e a capacidade medida pelo runtime no caminho AMD. |
| Longroad | Usar Series S automaticamente abaixo da configuração de memória de Series X e separar caches por console e adaptador. |
| Victory AMD / Jaxe AMD | Aplicar um teto de memória para texturas estacionadas nas placas menores usando o controle já suportado pelo Darner. Controles JAXE/VICTORY não são usados como variáveis inertes. |
| Foxhound | Manter o registro de pipelines e aquecer os efetivamente conhecidos. Quando não houver registros, adiar até a primeira sessão. |
| VIctory-xmem | A memória compartilhada depende do RADV modificado no Linux. Essa implementação não se aplica ao backend D3D12 no Windows. |
| VIctory Bogdy | Registrar e reaproveitar a preparação por perfil e driver. A verificação de preparação não equivale a medir FPS. |

- Mandy — https://github.com/ProjectLeonida/mandy
- ReVIctory — https://github.com/ReTerryDavis/ReVIctory
- Longroad — https://github.com/Lesloo/longroad
- Jaxe AMD — https://github.com/eikkapine/jaxe/tree/amd
- Foxhound — https://github.com/readmet3xt-lab/foxhound
- VIctory-xmem — https://github.com/lobomfz/VIctory-xmem
- VIctory Bogdy — https://github.com/ByBogdy/victory-bogdy

## Falha dos pipelines

Na amostra enviada, o ReVIctory selecionou a RX 6600 e inicializou D3D12.
O log imprimiu zero pipelines conhecidos e zero para preparar, seguido de
`os error 3`. Isso localiza o erro após a detecção de GPU, na fase de warm.
A mensagem do Windows não identifica qual arquivo estava ausente. O fluxo
antigo abria os arquivos de acompanhamento mesmo quando não havia trabalho.

No fork Luckyzx, um cache vazio termina a etapa antes de abrir esses arquivos
ou inicializar o dispositivo para aquecer pipelines. Erros de leitura do
registro são propagados com o caminho. Quando houver registros, o aquecimento
continua usando o cache identificado por GPU, versão e console.

## Segurança e verificação

O serviço permanece em loopback, com chave aleatória por sessão, validação de
Host e Origin, limite de corpo JSON e política de recursos locais. A reabertura
aceita só uma URL loopback válida, sem seguir redirecionamento. A extração recusa
caminhos ambíguos, nomes reservados do Windows e links. A compilação verifica
os arquivos do snapshot e o instalador Microsoft exige assinatura válida.
Os recibos locais detectam corrupção ou alterações acidentais. Um invasor
com controle do mesmo usuário pode alterar programas e recibos locais,
portanto os recibos não funcionam como DRM. Autenticidade da distribuição
depende do canal oficial e da assinatura do mantenedor.

O SHA-256 da amostra antiga fornecida ao VirusTotal corresponde ao executável
anterior. O relatório por motor não pôde ser obtido. A amostra nova foi
compilada a partir deste código, com apenas o fork Luckyzx e o Agility SDK
incluídos. Nenhuma conclusão de inexistência de malware ou de falso positivo
se baseia apenas nessa mudança de empacotamento.

## Validação

O painel foi exercitado em desktop e 390 px, com seleção de pasta de teste,
primeira abertura, detecção de exemplo, andamento, quatro temas e preferência
de movimento. A suíte Go verifica o perfil AMD/NVIDIA, o isolamento de cache,
o reparo por hash, as migrações e os limites da API. O núcleo Rust foi testado
sem arquivos do jogo. A execução em Windows AMD/NVIDIA, resultados de jogo, FPS
e a assinatura do executável permanecem pendentes de homologação.

## Painel V3.2 e preparação

O painel mantém o snapshot e o recibo do runtime V3.1.1. A atualização reaproveita o
executável verificado por SHA-256. A ideia segue o fluxo de reaproveitamento de
build e cache documentado no Longroad. Quando o runtime precisa ser compilado,
o Cargo usa Thin LTO, múltiplas unidades de código e um limite de tarefas
calculado pela RAM livre, memória comprometida disponível e CPU. Uma falha
identificada como falta de memória permite uma nova tentativa serial. O custo
na primeira instalação ainda depende do PC.

O progresso da preparação distingue etapas, alvos concluídos pelo Cargo,
shaders no cache e pipelines com total conhecido. Na etapa de vídeo, as
resoluções disponíveis acompanham o console selecionado. Tela cheia preenche
o monitor em modo sem bordas. O tamanho máximo se aplica à janela com bordas.
As opções de texturas controlam as cópias na GPU e as configurações ficam na
pasta de dados do launcher.

### V3.2.1

A atualização compila o runtime novo uma vez. O formato e as chaves dos
shaders continuam compatíveis com a V3.1.1. Ao aquecer o cache, o painel
conta os registros examinados no arquivo atual e separa as traduções novas,
as reutilizadas e as que falharam. Uma entrada com DXIL predominante
reutiliza o buffer do arquivo. O cálculo da chave aceita a assinatura e o
contêiner em partes e conserva os mesmos bytes de entrada do hash.

A página Atividade exibe a RAM residente do processo do jogo, seus bytes
privados e o maior valor privado observado nas amostras de cinco segundos.
O histórico atualiza as linhas visíveis e permite filtrar por tipo. Fechar
ou ocultar a aba deixa a sessão e a instalação em execução.

## Perfil Radeon e sessões na 3.2.5

ReVIctory lê as texturas de vídeo no envio das listas para acompanhar a rotação dos buffers do Bink. A Luckyzx aplica esse princípio ao seu caminho próprio de upload de planos R8 enquanto um vídeo está aberto em AMD. Em cenas renderizadas pelo jogo, continuam valendo os passes de animação e o cache normal. A RX 6600 também passa a usar a decisão automática de residência por nível de textura, baseada no orçamento DXGI e no suporte a recursos esparsos de nível 2. O mapeamento direto do VIctory-xmem depende de Mesa/RADV modificado no Linux.

Na abertura do painel, um código de uso único expira após dois minutos. O serviço valida a origem e troca esse código pela credencial da aba. O arquivo de estado do serviço guarda apenas a versão. Uma segunda abertura pede ao processo ativo que abra o navegador. O código Rust continua incluído para a compilação local.
