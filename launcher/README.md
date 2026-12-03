# Luckyzx Private Build · painel local

Extraia o ZIP para Windows e abra **Luckyzx Launcher.exe**. O aplicativo abre
a instalação no navegador padrão quando esta build ainda não está instalada.
Indique a pasta da sua cópia autorizada e confirme **Preparar instalação**.
O serviço continua em segundo plano com a aba fechada.

A primeira execução da build precisa de Rust 1.98.1, MSVC e Windows SDK. O
launcher localiza e prepara as ferramentas oficiais quando faltam. Reserve
35 GB para a primeira compilação. O Windows pode pedir autorização para o
instalador Microsoft. Depois de instalar a build, as sessões seguintes
verificam e reaproveitam o que já foi preparado.

O modo automático escolhe a GPU AMD ou NVIDIA e usa Series S em PCs com
memória limitada. Series X é escolhido automaticamente quando o perfil e
a capacidade da máquina permitem. Ray tracing, DLSS e geração de quadros
ficam desativados nesta integração. O ajuste usa memória disponível e não
garante um número de FPS. O diagnóstico consulta Shader Model na GPU escolhida
antes de preparar shaders.

No primeiro uso, pode não haver pipelines registrados. A etapa termina
normalmente e será retomada quando o jogo gerar o cache. O reparo recupera
componentes incluídos, reaproveita downloads e pode repetir uma etapa de
memória uma vez com menos trabalhos. O painel informa erros de driver,
permissão ou caminho que ainda precisam de intervenção.

Os dados ficam em `%LOCALAPPDATA%\LuckyzxLauncherV3`. A pasta configurada na
V2 é reaproveitada quando válida. Os saves de outras builds permanecem em
suas pastas. Use **Atividade → Exportar diagnóstico** para ver logs das
etapas e do hardware. Revise caminhos locais antes de compartilhar.

## Compilação e distribuição

Em um clone deste repositório, execute `python launcher/tools/prepare.py` para
montar a fonte e o SDK Agility 1.620.2 fixado. O script verifica o SHA-256 do
pacote NuGet original. Os ZIPs para distribuição já incluem os arquivos gerados.
No Windows x64, instale Go 1.23 ou superior e Python 3 com Pillow
(`python -m pip install Pillow`). Execute `launcher\Build.cmd`.
O script gera o ícone do executável a partir do mesmo SVG usado no painel
e grava o resultado em `launcher\dist`.

Baixe a versão publicada pelo mantenedor e confira o SHA-256 fornecido com
ela. A integridade dos componentes dentro do launcher é conferida por
arquivo, com backups em caso de reparo. Uma distribuição pública pode usar
assinatura Authenticode feita com certificado do mantenedor. O build de
teste fornecido aqui está sem assinatura. O hash identifica a amostra
exata, mas não substitui a assinatura nem a análise do antivírus. O launcher
não contém packer, antidebug ou código para alterar a proteção do Windows.

Runtime baseado no Darner, com licença e créditos da base preservados.
Veja [análise dos projetos e validação](../docs/luckyzx-integration.md).
