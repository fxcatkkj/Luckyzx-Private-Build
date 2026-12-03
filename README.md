<p align="center">
  <img src="launcher/web/logo.svg" alt="Luckyzx Private Build" width="128">
</p>

<h1 align="center">Luckyzx Private Build</h1>

<p align="center">
  <strong>Runtime adaptativo para Windows, com instalação guiada e configuração automática para AMD e NVIDIA.</strong>
</p>

<p align="center">
  <img alt="Windows 10 e 11" src="https://img.shields.io/badge/Windows-10%20%7C%2011-7c6cf2?style=for-the-badge&logo=windows11&logoColor=white">
  <img alt="AMD e NVIDIA" src="https://img.shields.io/badge/GPU-AMD%20%7C%20NVIDIA-e75f91?style=for-the-badge">
  <img alt="Ray tracing desligado" src="https://img.shields.io/badge/RT-desligado-59d9b2?style=for-the-badge">
  <img alt="Versão 3" src="https://img.shields.io/badge/Launcher-V3-f3c76f?style=for-the-badge">
</p>

> [!IMPORTANT]
> A Luckyzx Private Build não inclui jogos, executáveis, pacotes ou recursos protegidos de terceiros. Use somente arquivos obtidos legalmente e extraídos por você. O projeto não é afiliado à Microsoft, AMD, NVIDIA ou a qualquer desenvolvedora ou publicadora de jogos.

## O que é a Luckyzx

A Luckyzx Private Build é um fork experimental do runtime Darner acompanhado por um launcher local próprio. O launcher executa em segundo plano e abre uma interface web real no navegador padrão. Nela, a pessoa escolhe a pasta do jogo, acompanha as verificações e recebe um perfil compatível com o hardware detectado.

Existe somente uma build no instalador: **Luckyzx Private Build**. O usuário não precisa comparar forks, copiar configurações ou escolher manualmente entre AMD e NVIDIA.

### Destaques

- painel 100% web servido somente no computador local;
- instalação em etapas, com retomada após interrupções;
- detecção da GPU usada, VRAM, RAM, CPU, driver e versão do Windows;
- perfis separados para AMD e NVIDIA;
- seleção automática entre Series S e Series X conforme a memória disponível;
- ray tracing, DLSS e geração de quadros desativados no perfil estável atual;
- validação de Shader Model antes da preparação pesada;
- caches separados por GPU, adaptador e console;
- preparação de shaders e pipelines com tratamento de cache vazio;
- reparo por SHA-256 dos componentes distribuídos;
- nova tentativa serial quando uma etapa falha por pressão de memória;
- saves preservados durante reparos e atualizações;
- logs detalhados e relatório de diagnóstico exportável.

## Requisitos

| Componente | Mínimo de instalação | Recomendado |
| --- | --- | --- |
| Sistema | Windows 10 2004 x64 | Windows 11 atualizado |
| GPU | AMD ou NVIDIA com Direct3D 12 e Shader Model 6.6 | 8 GB de VRAM ou mais |
| Memória | 16 GB de RAM | 24–32 GB de RAM |
| Armazenamento | SSD com 35 GB livres durante o primeiro build | SSD NVMe |
| Driver | Driver compatível com a GPU detectada | Driver estável recente |
| Internet | Necessária na primeira preparação | Conexão estável |

> [!NOTE]
> Cumprir os requisitos não garante FPS, estabilidade ou compatibilidade completa. O runtime está em desenvolvimento e o resultado varia conforme driver, versão dos arquivos, GPU e memória disponível.

## Instalação rápida

1. Baixe o ZIP da versão oficial.
2. Extraia todo o conteúdo para uma pasta comum. Não execute diretamente de dentro do ZIP.
3. Abra **`Luckyzx Launcher.exe`**.
4. Na primeira abertura, a página de **Instalação** será mostrada automaticamente no navegador padrão.
5. Selecione a pasta que contém sua cópia legal e confirme a preparação.
6. Mantenha o programa em execução enquanto o painel verifica, baixa e compila os componentes necessários.

O launcher continua trabalhando em segundo plano se a aba for fechada. Ao abrir o executável novamente, ele recupera a sessão local e continua do último estado seguro registrado.

### O que acontece na primeira preparação

```mermaid
flowchart TD
    A[Selecionar pasta] --> B[Validar arquivos]
    B --> C[Detectar AMD ou NVIDIA]
    C --> D[Verificar driver e Shader Model]
    D --> E[Escolher perfil e console]
    E --> F[Preparar ferramentas e runtime]
    F --> G[Aquecer shaders e pipelines]
    G --> H[Revisão final e atalho]
```

Quando Rust, MSVC ou Windows SDK estiverem ausentes, o launcher prepara as ferramentas oficiais necessárias. O Windows pode solicitar permissão para instalar componentes assinados pela Microsoft. A primeira compilação é a etapa mais demorada; as próximas execuções reaproveitam downloads e artefatos válidos.

## Configuração automática

O perfil é calculado usando a GPU realmente selecionada, a VRAM dedicada, a RAM total e disponível, o driver e os recursos expostos pelo Direct3D 12.

| Situação detectada | Ajuste inicial |
| --- | --- |
| AMD | Caminho AMD, largura de onda medida pelo runtime e limites de memória adaptativos |
| NVIDIA | Caminho NVIDIA e seleção compatível de largura de onda |
| Cerca de 8 GB de VRAM | Series S, texturas estacionadas limitadas e maior reserva de segurança |
| 16 GB de RAM | Menos tarefas paralelas durante compilação e preparação |
| 24 GB ou mais | Paralelismo moderado conforme memória livre |
| 32 GB e VRAM alta | Series X disponível para perfis que comportem o uso de memória |
| Windows 10 sem SM 6.6 do sistema | Uso do DirectX Agility SDK verificado |
| Nenhum pipeline conhecido | Preparação adiada sem tratar cache vazio como falha |

A RX 6600 com 8 GB de VRAM e 16 GB de RAM, por exemplo, recebe um perfil conservador de Series S, RT desligado, menor paralelismo e reserva de memória. O painel mostra o motivo de cada escolha.

## Recuperação automática

O launcher tenta corrigir somente problemas para os quais existe uma ação segura e verificável.

- **Arquivo distribuído ausente ou alterado** — restaura a cópia validada por SHA-256.
- **Download interrompido** — continua usando `Range` e valida novamente o arquivo final.
- **Cache de pipeline vazio** — encerra a fase normalmente e deixa o runtime registrar pipelines na primeira sessão.
- **Pressão de memória** — tenta novamente uma vez com um único trabalho e sem apagar caches válidos.
- **Pasta antiga válida** — migra a configuração da V2 sem mover saves de outros runtimes.
- **GPU diferente da selecionada** — interrompe a preparação em vez de compilar silenciosamente para outro adaptador.
- **Ferramenta oficial ausente** — orienta ou prepara o componente necessário, mantendo o log da ação.

Erros de driver, permissões bloqueadas, arquivos do jogo danificados ou incompatibilidades reais ainda podem exigir intervenção. O painel nunca deve declarar uma correção que não conseguiu confirmar.

## Dados, saves e caches

Os dados do launcher ficam em:

```text
%LOCALAPPDATA%\LuckyzxLauncherV3
```

O diretório contém preferências, recibos de instalação, relatórios, downloads reaproveitáveis e logs do launcher. Os caches do runtime são isolados pela GPU e pelo perfil de console. Reparar ou atualizar o launcher não apaga saves do usuário.

Não compartilhe relatórios sem revisá-los: eles podem conter caminhos locais e informações do hardware.

## Diagnóstico e suporte

Abra **Atividade → Exportar diagnóstico** no painel. Ao relatar um problema, informe:

1. o relatório exportado pelo launcher;
2. o log da sessão que falhou;
3. GPU e versão do driver;
4. Windows 10 ou 11 e número da build;
5. em qual etapa o erro apareceu.

### Problemas comuns

| Sintoma | O que verificar |
| --- | --- |
| Página não abriu | Abra o launcher novamente; o serviço usa uma porta local aleatória |
| A página abriu, mas perdeu a sessão | Use a aba aberta pelo executável atual; a chave muda a cada processo |
| Shader Model abaixo de 6.6 | Atualize o driver e execute novamente o diagnóstico |
| Erro de caminho na preparação | Confirme a pasta, permissões e presença de `game_scarlett_master.exe` |
| Build parou por memória | Feche programas pesados; a segunda tentativa usa modo serial |
| Antivírus colocou o arquivo em quarentena | Confira o SHA-256 da publicação e envie a amostra ao fornecedor para análise |

## Segurança e integridade

- o painel escuta somente em loopback;
- cada execução usa uma chave aleatória de sessão;
- Host, Origin, tipo e tamanho das requisições são validados;
- arquivos ZIP com travessia de caminho, links ou nomes reservados são recusados;
- componentes e downloads conhecidos são conferidos por SHA-256;
- o instalador de ferramentas Microsoft exige assinatura digital válida;
- o projeto não usa packer, antidebug ou técnicas para burlar o Windows Defender;
- recibos locais ajudam a detectar corrupção acidental, mas não são DRM.

O executável de teste pode aparecer como **publicador desconhecido** enquanto não houver uma assinatura Authenticode emitida para o mantenedor. Um hash confirma que duas amostras são idênticas; ele não substitui assinatura digital nem análise de segurança.

## Interface do launcher

O painel V3 inclui quatro temas, animações suaves, preferência de movimento reduzido, cursor circular, layout responsivo e acompanhamento em tempo real.

| Área | Função |
| --- | --- |
| Biblioteca | Estado da build, perfil ativo e inicialização |
| Instalação | Etapas, pasta, preferências e progresso |
| Preferências | Tema, movimento e comportamento do perfil |
| Diagnóstico | Hardware, compatibilidade e verificações |
| Atividade | Logs, ações recentes e exportação do relatório |

## Compilando o projeto

### Launcher

Requer Go 1.23 ou superior e Python para preparar os recursos.

```powershell
git clone https://github.com/fxcatkkj/Luckyzx-Private-Build.git
cd Luckyzx-Private-Build
python launcher/tools/prepare.py
launcher\Build.cmd
```

O executável é criado em `launcher\dist`. O script de preparação baixa o DirectX Agility SDK 1.620.2 da fonte oficial e valida o SHA-256 esperado.

### Runtime

O primeiro build no Windows usa Rust 1.98.1 fixado, Cargo lockado, Visual Studio Build Tools e Windows SDK. Para desenvolvimento manual, instale o workload **Desktop development with C++** e preserve o arquivo `Cargo.lock`.

```powershell
cargo build --release --locked -p darner
cargo test --locked
```

Consulte [a documentação de integração](docs/luckyzx-integration.md) para entender quais ideias foram avaliadas e por que mudanças incompatíveis não foram transplantadas entre forks.

## Estado do projeto

| Parte | Estado |
| --- | --- |
| Painel web local | Funcional |
| Instalação guiada e retomada | Funcional |
| Detecção AMD/NVIDIA | Implementada |
| Perfil automático de memória | Implementado |
| Reparo e verificação por hash | Implementado |
| Cache vazio de pipelines | Corrigido |
| Testes Go e núcleo Rust | Passando |
| Homologação ampla em GPUs reais | Em andamento |
| Assinatura Authenticode | Pendente |

## Origem e créditos

A Luckyzx Private Build nasceu de uma base Darner e preserva a licença e os créditos correspondentes. O trabalho de integração também avaliou técnicas e decisões documentadas em Mandy, ReVIctory, Longroad, Jaxe/Victory AMD, Foxhound, VIctory-xmem e Victory Bogdy. A revisão não significa que código incompatível foi copiado indiscriminadamente.

Veja a lista detalhada e as decisões técnicas em [docs/luckyzx-integration.md](docs/luckyzx-integration.md).

## Licença

Os arquivos seguem as licenças indicadas no repositório e em cada componente de terceiros. Consulte [LICENSE](LICENSE), os avisos mantidos nos respectivos módulos e [docs/asset-policy.md](docs/asset-policy.md) antes de redistribuir.

<p align="center">
  <strong>Luckyzx Private Build</strong><br>
  Detectar. Preparar. Jogar.
</p>
