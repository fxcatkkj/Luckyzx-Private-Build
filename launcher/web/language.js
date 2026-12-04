'use strict';

// Runtime diagnostics retain their original wording in the full log.
let language = 'pt-BR';
const english = Object.fromEntries(`Ir para o conteúdo|Skip to content
Abrindo o painel local…|Opening the local dashboard…
Seções|Sections
Biblioteca|Library
Instalação|Installation
Diagnóstico|Diagnostics
Atividade|Activity
Preferências|Preferences
Detectando GPU|Detecting GPU
Consultando o computador|Checking hardware
Encerrar serviço|Shut down launcher
Idioma|Language
Serviço local|Local service
Prévia · hardware de exemplo e execução desativada|Preview · sample hardware, execution disabled
Conexão local interrompida. Abra o executável para reconectar.|Connection lost. Open the launcher to reconnect.
Ver atividade|View activity
Silenciar música|Mute music
Ativar som|Unmute music
Gerenciar instalação|Manage installation
Instalação pendente|Installation pending
Preparar jogo|Prepare game
Ajustar perfil|Edit profile
Placa de vídeo|Graphics card
Perfil efetivo|Active profile
RAM disponível|Available RAM
Selecione sua cópia e prepare a Luckyzx Private Build.|Select your game folder and prepare Luckyzx Private Build.
Etapas|Steps
Seu jogo|Your game
Perfil de vídeo|Video profile
Preparação|Preparation
Onde está o jogo?|Where is your game?
Selecione a pasta que contém|Select the folder containing
Pasta ou executável|Folder or executable
Procurar|Browse
Conferir e continuar|Check and continue
Seu computador|Your computer
VRAM dedicada|Dedicated VRAM
Disco livre|Free disk space
Usar recomendado|Use recommended
GPU detectada|Detected GPU
Detectando…|Detecting…
Perfil salvo|Saved profile
Shaders em paralelo|Parallel shader tasks
Preparar shaders antes de jogar|Prepare shaders before playing
Consome tempo na instalação e pode reduzir travadas na primeira sessão.|Takes time during setup and can reduce stutter in the first session.
Voltar|Back
Preparar instalação|Prepare installation
Preparando|Preparing
Progresso da etapa|Stage progress
Rever instalação|Review installation
Retomar|Resume
Atividade recente|Recent activity
Ver atividade|View activity
Último lote de shaders|Last shader batch
Reutilizados|Reused
Traduzidos|Translated
Sem tradução|Unsupported
Eventos da instalação|Installation events
Verificações da instalação e do hardware atual.|Check your installation and hardware.
Detectar novamente|Detect again
Reparar instalação|Repair installation
Preparar shaders|Prepare shaders
Exportar diagnóstico|Export diagnostics
Preparação, reparo e mensagens da última sessão.|Preparation, repairs and messages from the last session.
Última sessão|Last session
O jogo ainda não foi iniciado.|The game has not started yet.
Memória do processo|Process memory
RAM residente|Resident RAM
Memória privada|Private memory
Pico privado observado|Peak private memory observed
Eventos|Events
Abrir pasta|Open folder
Buscar nos eventos|Search events
Tipo de evento|Event type
Todos os eventos|All events
Avisos|Warnings
Erros|Errors
Concluídos|Completed
Personalize o painel e o perfil da próxima sessão.|Customize the dashboard and your next session.
Salvar alterações|Save changes
Aparência|Appearance
Tema|Theme
Grafite|Graphite
Titânio|Titanium
Ardósia|Slate
Prata|Silver
Animações|Animations
Respeita movimento reduzido do sistema.|Follows the system reduced-motion setting.
Cursor circular|Circle cursor
Jogo|Game
Automática|Automatic
Estatísticas em jogo|In-game statistics
Recuperação|Recovery
Retomar preparação interrompida|Resume interrupted preparation
Reparar componentes ao iniciar|Repair components on startup
Pasta de dados|Data folder
Repositório|Repository
Serviço local ativo|Local service online
Qualidade gráfica|Graphics quality
Recomendada|Recommended
Desempenho|Performance
Equilibrada|Balanced
Qualidade|Quality
Texturas|Textures
Automáticas|Automatic
Baixas|Low
Reduzidas|Reduced
Médias|Medium
Altas|High
Completas|Full
Automático|Automatic
Resolução de saída|Output resolution
Limite de FPS|FPS limit
Sem limitador|Uncapped
Modo de exibição|Display mode
Janela sem bordas|Borderless window
Janela com bordas|Windowed
Tela cheia · preencher monitor|Full screen · fill monitor
Tamanho máximo da janela|Maximum window size
Cancelar|Cancel
Encerrar|Close
Reprodutor de música|Music player
Reproduzir|Play music
Pausar música|Pause music
Posição da música|Track position
Faixa indisponível|Track unavailable
GPU não selecionada|No GPU selected
Detectando GPU…|Detecting GPU…
Em jogo|In game
Build instalada|Build installed
Encerrar sessão|End session
Ver preparação|View preparation
Iniciar jogo|Start game
Iniciando…|Starting…
Trabalho em andamento|Work in progress
Uma etapa precisa de atenção|A step needs attention
Etapas concluídas|Stages complete
Concluído|Complete
Instalação pronta|Installation ready
Atenção|Attention
Pausado|Paused
Progresso preservado|Progress saved
Interrompido|Interrupted
Retome a preparação|Resume preparation
Em andamento|In progress
Sessão em andamento|Session in progress
Preparando sua build|Preparing your build
Aguardando instalação|Waiting for installation
Escolha a pasta do jogo para começar.|Choose your game folder to start.
Pausar|Pause
Em jogo · a cada 5 s|In game · every 5 s
Última amostra|Last sample
Conferido|Verified
Pendente|Pending
Resolver|Resolve
Arquivos do jogo|Game files
Runtime e dependências|Runtime and dependencies
Preferências e saves|Preferences and saves
Compilar pipelines|Compile pipelines
Conferência final|Final checks
Nenhum evento corresponde ao filtro.|No matching events.
Aguardando o primeiro evento.|Waiting for the first event.
Aguardando resposta do serviço local…|Waiting for the local service…
Abra o painel pelo Luckyzx Launcher.exe.|Open the dashboard from Luckyzx Launcher.exe.
Encerrar sessão?|End session?
Salve o progresso no jogo antes de fechar.|Save your game before closing.
Encerrar o launcher?|Shut down the launcher?
O serviço local será fechado. Abra o executável para voltar.|The local service will close. Open the launcher to restart it.
Serviço encerrado. Você pode fechar esta aba.|Service stopped. You can close this tab.
Perfil recomendado selecionado.|Recommended profile selected.
Preferências salvas.|Preferences saved.
Adaptador gráfico|Graphics adapter
Sistema operacional|Operating system
Memória RAM|System memory
Memória comprometida|Committed memory
Instruções do processador|CPU instructions
Processador|Processor
Disco de dados|Data drive
Componentes locais|Local components
Selecione sua pasta na instalação.|Select your folder in Installation.
A seleção usa a GPU e a memória detectadas. RT desligado.|Based on your GPU and memory. Ray tracing is off.
Memória limitada. O perfil automático começa em Series S e restringe tarefas paralelas.|Limited memory. The automatic profile starts with Series S and limits parallel tasks.
Preparando seu espaço…|Preparing your workspace…
Tudo preparado. Você pode iniciar uma sessão.|Everything is ready. You can start a session.
Conferindo e preparando os componentes incluídos…|Checking and preparing bundled components…
Aplicando preferências e preservando seus dados…|Applying preferences and preserving your data…
Preparando shaders; os já concluídos são reaproveitados…|Preparing shaders and reusing completed entries…
Compilando pipelines registrados em sessões anteriores…|Compiling pipelines recorded in earlier sessions…
Conferência final concluída; arquivos do jogo preservados.|Final checks complete. Game files preserved.
Sessão em andamento. Você pode fechar esta aba.|Session running. You can close this tab.
Processo iniciado; aguardando execução do runtime.|Process started. Waiting for the runtime.
A instalação continua em segundo plano|Installation continues in the background
`.trim().split('\n').map(line => line.split('|')));

function tr(value) {
  const original = String(value);
  if (language !== 'en') return original;
  if (Object.hasOwn(english, original)) return english[original];
  return original.replace(/^(\d+) tarefas? (?:por vez|em paralelo)$/, '$1 parallel task(s)')
    .replace(/^(\d+) alvos compilados · (\d+) reaproveitados pelo Cargo\.$/, '$1 targets compiled · $2 reused by Cargo.')
    .replace(/^Arquivo (\d+) de (\d+) · (\d+) de (\d+) registros de shader analisados\.$/, 'File $1 of $2 · $3 of $4 shader records checked.')
    .replace(/(\d) de (\d)/g, '$1 of $2').replace(/ decorrido$/, ' elapsed')
    .replace(' FPS máx.', ' FPS cap').replace(' · Sem limitador', ' · Uncapped')
    .replace(/^(\d+) shaders no cache$/, '$1 cached shaders');
}

// Capture UI strings before the first render. Dynamic state is localized by render().
const labels = [];
function captureLabels(parent) {
  const walker = document.createTreeWalker(parent, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode, original = node.data;
    if (Object.hasOwn(english, original.trim())) labels.push(() => {
      node.data = original.replace(original.trim(), tr(original.trim()));
    });
  }
  for (const element of parent.querySelectorAll('[aria-label],[title],[placeholder]')) {
    for (const name of ['aria-label','title','placeholder']) {
      const original = element.getAttribute(name);
      if (original && Object.hasOwn(english, original)) labels.push(() => element.setAttribute(name, tr(original)));
    }
  }
}
