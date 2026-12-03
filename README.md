<p align="center"><img src="launcher/web/logo.svg" width="104" alt="Logo da Luckyzx"></p>

<h1 align="center">Luckyzx Private Build</h1>
<p align="center">Runtime experimental de Xbox Series X|S para Windows, baseado no Darner.</p>

<p align="center">
  <a href="#primeira-instalação">Instalação</a> ·
  <a href="#compatibilidade">Compatibilidade</a> ·
  <a href="#diagnóstico">Diagnóstico</a>
</p>

## Primeira instalação

1. Extraia o pacote Windows fornecido pelo mantenedor e abra **Luckyzx Launcher.exe**.
2. No painel que abre no navegador, selecione a pasta da sua cópia do jogo. Nela deve estar o arquivo `game_scarlett_master.exe`.
3. Selecione **Preparar instalação**. Na primeira vez, reserve 35 GB livres e mantenha a conexão ativa para a compilação local e o download das ferramentas necessárias.
4. Quando a instalação terminar, abra o jogo pela **Biblioteca**.

Ao atualizar da V3.0, encerre o serviço antigo pelo botão de energia antes de abrir o executável novo. A V3.1 reaproveita a pasta configurada e os saves da Luckyzx e prepara uma nova versão do runtime.

## Compatibilidade

O launcher foi feito para Windows 10 2004 ou posterior e Windows 11, em x64. A GPU AMD ou NVIDIA precisa oferecer Direct3D 12 e Shader Model 6.6 com o driver instalado. O diagnóstico verifica o adaptador selecionado antes de preparar os shaders.

Em PCs com 16 GB de RAM e 8 GB de VRAM, o perfil automático prioriza Series S e reduz o paralelismo na preparação. Ray tracing, DLSS e geração de quadros vêm desativados no perfil gerenciado pelo launcher. O desempenho depende da GPU, do driver e da memória disponível.

## Diagnóstico

Em **Atividade → Exportar diagnóstico**, baixe o relatório da instalação e da sessão. Ao relatar uma falha, inclua a etapa, a GPU, o driver e a versão do Windows. Revise os caminhos locais antes de compartilhar.

No modo janela, a barra de título mostra o FPS medido, o tempo por quadro e as chamadas de desenho por quadro. O limite ajustado no painel é a meta do perfil.

## Código-fonte e créditos

O guia de compilação está no [README do launcher](launcher/README.md). As decisões sobre GPU, shaders e reparo estão nas [notas de integração](docs/luckyzx-integration.md).

A Luckyzx integra o [Darner](https://codefloe.com/TrustNo1/Darner) e preserva os [créditos](CREDITS.md) e a [licença GPL-3.0](LICENSE) da base. O pacote inclui o código do runtime e o SDK Agility. Os arquivos do jogo vêm da sua própria cópia legal. Consulte a [política de arquivos](docs/asset-policy.md).
