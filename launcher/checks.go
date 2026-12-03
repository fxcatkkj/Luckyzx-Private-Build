package main

import (
	"debug/pe"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func normalizeGame(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), "\"")
	if path == "" {
		return "", fmt.Errorf("Escolha a pasta ou o executável do jogo.")
	}
	p, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	f, e := os.Stat(p)
	if e != nil {
		return "", fmt.Errorf("Caminho não encontrado: %s", p)
	}
	if f.IsDir() {
		candidate := filepath.Join(p, GameExe)
		if _, e = os.Stat(candidate); e == nil {
			return candidate, nil
		}
		entries, e := os.ReadDir(p)
		if e != nil {
			return "", e
		}
		found := []string{}
		for _, d := range entries {
			if d.IsDir() {
				x := filepath.Join(p, d.Name(), GameExe)
				if f, e := os.Stat(x); e == nil && !f.IsDir() {
					found = append(found, x)
				}
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		return "", fmt.Errorf("Selecione a pasta que contém %s. Foram encontrados %d candidatos na primeira subpasta.", GameExe, len(found))
	}
	if !strings.EqualFold(filepath.Base(p), GameExe) {
		return "", fmt.Errorf("Selecione %s, não o executável do launcher.", GameExe)
	}
	return p, nil
}
func validateGame(path string) error {
	for _, n := range gameFiles {
		f, e := os.Stat(filepath.Join(filepath.Dir(path), n))
		if e != nil || f.IsDir() || f.Size() == 0 {
			return fmt.Errorf("Arquivo essencial ausente ou vazio: %s. Restaure-o pela origem da sua cópia do jogo.", n)
		}
	}
	f, e := pe.Open(path)
	if e != nil {
		return fmt.Errorf("Executável do jogo não é um PE válido: %w", e)
	}
	defer f.Close()
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("O executável do jogo precisa ser x64.")
	}
	return nil
}
func checks(s Settings, h Hardware, installed map[string]Installed) []Check {
	c := []Check{}
	add := func(id, name, status, detail string) { c = append(c, Check{id, name, status, detail}) }
	if !h.Detected {
		return []Check{{"hardware", "Detectando computador", "pending", "Consultando Windows, processador, memória e adaptadores…"}}
	}
	if !h.Windows || h.Arch != "amd64" || h.Build < 19041 {
		add("os", "Windows x64", "error", "O painel pode ser visualizado aqui; a Luckyzx Private Build exige Windows 10 2004+ x64 ou Windows 11 x64.")
	} else {
		add("os", "Sistema operacional", "ok", h.OS+" · x64")
	}
	if h.GPU == nil {
		add("gpu", "Placa de vídeo", "error", "Nenhuma GPU compatível com a seleção foi detectada. Confira o driver ou selecione outro adaptador.")
	} else {
		g := h.GPU
		status := "ok"
		detail := fmt.Sprintf("%s · %.1f GB de VRAM dedicada", g.Name, float64(g.VRAM)/1024)
		if !supportsVendor(s.Runtime, g.Vendor) {
			status = "error"
			detail += ". O fabricante desta GPU não corresponde ao suporte desta integração."
		} else if g.DeviceStatus != 0 {
			status = "error"
			detail += fmt.Sprintf(". Windows informou erro %d no dispositivo.", g.DeviceStatus)
		} else if g.VRAM < 7500 {
			status = "warning"
			detail += ". Abaixo de 8 GB: maior risco de falta de memória."
		}
		add("gpu", "Adaptador gráfico", status, detail)
		ds := "ok"
		if g.Driver == "" || g.Driver == "Não detectado" {
			ds = "warning"
		}
		add("driver", "Driver", ds, g.Driver+" · capacidade DirectX/mesh shaders será confirmada pelo runtime")
	}
	if h.RAM == 0 {
		add("ram", "Memória RAM", "error", "Não foi possível medir a memória disponível.")
	} else {
		status := "ok"
		if h.RAM < 30 {
			status = "warning"
		}
		add("ram", "Memória RAM", status, fmt.Sprintf("%.1f GB instalados · %.1f GB livres. 16 GB exige cuidados; não garante estabilidade.", h.RAM, h.Available))
	}
	status := "ok"
	if h.CommitFree < 24 {
		status = "warning"
	}
	add("commit", "Memória comprometida", status, fmt.Sprintf("%.1f GB livres de %.1f GB de limite RAM + paginação. O launcher não altera a paginação do Windows.", h.CommitFree, h.Commit))
	if sourceRuntime(s.Runtime) && !h.AVX2 {
		add("avx2", "Instruções do processador", "error", "Este projeto exige AVX2 e o Windows não confirmou esse recurso.")
	}
	if !h.AVX {
		add("cpu", "Processador", "warning", h.CPU+" · AVX não confirmado; a compatibilidade depende do runtime.")
	} else {
		add("cpu", "Processador", "ok", fmt.Sprintf("%s · %d threads", h.CPU, h.Threads))
	}
	if s.Game == "" {
		add("game", "Arquivos do jogo", "pending", "Selecione sua pasta na instalação.")
	} else if e := validateGame(s.Game); e != nil {
		add("game", "Arquivos do jogo", "error", e.Error())
	} else {
		add("game", "Arquivos do jogo", "ok", "9 arquivos essenciais presentes e executável x64. Não é uma validação de todos os pacotes do jogo.")
	}
	status = "ok"
	if h.FreeDisk < 8 {
		status = "error"
	}
	add("disk", "Disco de dados", status, fmt.Sprintf("%.1f GB livres · mínimo de 8 GB para preparar componentes e iniciar o cache; o uso pode crescer.", h.FreeDisk))
	i, ok := installed[s.Runtime]
	if !ok {
		add("components", "Componentes locais", "pending", "Serão preparados a partir dos pacotes incluídos no executável.")
	} else if !i.Verified {
		add("components", "Componentes locais", "pending", "Instalados; a integridade será conferida na preparação ou antes de jogar.")
	} else {
		add("components", "Componentes locais", "ok", "Runtime, DirectX Agility e Visual C++ conferidos por SHA-256.")
	}
	return c
}
func blocking(cs []Check) error {
	for _, c := range cs {
		if c.Status == "error" {
			return fmt.Errorf("%s: %s", c.Name, c.Detail)
		}
	}
	return nil
}
