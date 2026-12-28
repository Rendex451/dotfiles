// main.go
package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Структура темы, соответствующая JSON-файлам
type Theme struct {
	Name            string            `json:"name"`
	Wallpaper       string            `json:"wallpaper"`
	AlacrittyTheme  string            `json:"alacritty_theme"`
	GtkTheme        string            `json:"gtk_theme"`
	KvantumTheme    string            `json:"kvantum_theme"`
	NvimTheme       string            `json:"nvim_theme"`
	BackgroundStyle string            `json:"background_style"` // "dark" или "light"
	Colors          map[string]string `json:"colors"`
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}

	command := os.Args[1]
	switch command {
	case "apply":
		if len(os.Args) < 3 {
			fmt.Println("Ошибка: Укажите имя темы для применения. Пример: hypr-theme apply nothing")
			os.Exit(1)
		}
		themeName := os.Args[2]
		if err := applyTheme(themeName); err != nil {
			fmt.Printf("Ошибка при применении темы: %v\n", err)
			os.Exit(1)
		}
	case "list":
		if err := listThemes(); err != nil {
			fmt.Printf("Ошибка при получении списка тем: %v\n", err)
			os.Exit(1)
		}
	default:
		printUsage()
	}
}

func printUsage() {
	fmt.Println("Использование:")
	fmt.Println("  hypr-theme list              - Показать список доступных тем")
	fmt.Println("  hypr-theme apply <theme>     - Применить цветовую схему")
}

// Раскрытие символа '~' в абсолютный путь
func expandPath(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// Список доступных тем
func listThemes() error {
	home, _ := os.UserHomeDir()
	themesDir := filepath.Join(home, ".config/hypr-theme/themes")

	files, err := os.ReadDir(themesDir)
	if err != nil {
		return fmt.Errorf("не удалось прочитать директорию тем: %w", err)
	}

	fmt.Println("Доступные темы:")
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".json") {
			name := strings.TrimSuffix(file.Name(), ".json")
			fmt.Printf("  - %s\n", name)
		}
	}
	return nil
}

// Применение темы
func applyTheme(themeName string) error {
	home, _ := os.UserHomeDir()
	themeFile := filepath.Join(home, ".config/hypr-theme/themes", themeName+".json")

	data, err := os.ReadFile(themeFile)
	if err != nil {
		return fmt.Errorf("тема '%s' не найдена или не может быть прочитана: %w", themeName, err)
	}

	var theme Theme
	if err := json.Unmarshal(data, &theme); err != nil {
		return fmt.Errorf("ошибка парсинга JSON темы: %w", err)
	}

	fmt.Printf("Применение темы [%s]...\n", theme.Name)

	// 1. Шаблоны и пути для генерации
	templates := map[string]string{
		"hyprland.tmpl": "~/.config/hypr/colors.conf",
		"waybar.tmpl":   "~/.config/waybar/colors.css",
		"wlogout.tmpl":  "~/.config/wlogout/colors.css",
		"rofi.tmpl":     "~/.config/rofi/colors.rasi",
		"nvim.tmpl":     "~/.config/nvim/lua/dynamic-colors.lua",
	}

	for tmplName, outPath := range templates {
		tmplPath := filepath.Join(home, ".config/hypr-theme/templates", tmplName)
		expandedOut := expandPath(outPath)

		if err := renderTemplate(tmplPath, expandedOut, theme); err != nil {
			fmt.Printf("[Предупреждение] Ошибка рендеринга шаблона %s: %v\n", tmplName, err)
		} else {
			fmt.Printf("  ✔ Сгенерирован %s\n", outPath)
		}
	}

	// 2. Тема Alacritty
	if err := applyAlacritty(theme.AlacrittyTheme); err != nil {
		fmt.Printf("[Предупреждение] Не удалось обновить тему Alacritty: %v\n", err)
	} else {
		fmt.Println("  ✔ Переключена тема Alacritty")
	}

	// 3. Обновление обоев
	if err := applyWallpaper(theme.Wallpaper); err != nil {
		fmt.Printf("[Предупреждение] Не удалось обновить обои: %v\n", err)
	} else {
		fmt.Println("  ✔ Обои установлены")
	}

	// 4. GTK-тема через gsettings
	// if err := applyGtk(theme); err != nil {
	// 	fmt.Printf("[Предупреждение] Не удалось обновить GTK тему: %v\n", err)
	// } else {
	// 	fmt.Println("  ✔ Обновлены параметры GTK")
	// }

	// 5. Тема Kvantum (QT)
	// if err := applyKvantum(theme.KvantumTheme); err != nil {
	// 	fmt.Printf("[Предупреждение] Не удалось обновить Kvantum: %v\n", err)
	// } else {
	// 	fmt.Println("  ✔ Обновлены параметры Kvantum")
	// }

	// 6. Сигналы обновления процессам
	reloadProcesses()

	fmt.Println("Тема успешно применена!")
	return nil
}

func hexToRGB(hex string) string {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return "0, 0, 0"
	}
	r, _ := strconv.ParseUint(hex[0:2], 16, 8)
	g, _ := strconv.ParseUint(hex[2:4], 16, 8)
	b, _ := strconv.ParseUint(hex[4:6], 16, 8)
	return fmt.Sprintf("%d, %d, %d", r, g, b)
}

func renderTemplate(tmplPath, outputPath string, theme Theme) error {
	tmpl, err := template.New(filepath.Base(tmplPath)).Funcs(template.FuncMap{
		"hexToRgb": hexToRGB,
	}).ParseFiles(tmplPath)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return err
	}

	outFile, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	return tmpl.Execute(outFile, theme)
}

func applyAlacritty(themeName string) error {
	if themeName == "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	linkPath := filepath.Join(home, ".config/alacritty/themes/current_theme.toml")
	targetFile := themeName + ".toml"

	_ = os.Remove(linkPath)
	return os.Symlink(targetFile, linkPath)
}

func applyWallpaper(wallPath string) error {
	if wallPath == "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	resolvedWall := expandPath(wallPath)
	linkPath := filepath.Join(home, ".config/hypr/current_background.jpg")

	if err := os.MkdirAll(filepath.Dir(linkPath), 0755); err != nil {
		return err
	}

	_ = os.Remove(linkPath)
	if err := os.Symlink(resolvedWall, linkPath); err != nil {
		return err
	}

	_ = exec.Command("awww", "img", linkPath).Run()
	return nil
}

// Применение настроек GTK
func applyGtk(theme Theme) error {
	if theme.GtkTheme == "" {
		return nil
	}
	// Устанавливаем имя GTK темы
	_ = exec.Command("gsettings", "set", "org.gnome.desktop.interface", "gtk-theme", theme.GtkTheme).Run()

	// Устанавливаем глобальную предпочтительную схему (prefer-dark или prefer-light)
	style := "prefer-dark"
	if theme.BackgroundStyle == "light" {
		style = "prefer-light"
	}
	_ = exec.Command("gsettings", "set", "org.gnome.desktop.interface", "color-scheme", style).Run()
	return nil
}

// Применение настроек Kvantum (QT)
func applyKvantum(kvTheme string) error {
	if kvTheme == "" {
		return nil
	}
	home, _ := os.UserHomeDir()
	kvconfigPath := filepath.Join(home, ".config/Kvantum/kvantum.kvconfig")

	if err := os.MkdirAll(filepath.Dir(kvconfigPath), 0755); err != nil {
		return err
	}

	content, err := os.ReadFile(kvconfigPath)
	if err != nil {
		// Создаем новый файл, если его нет
		newContent := fmt.Sprintf("[General]\ntheme=%s\n", kvTheme)
		return os.WriteFile(kvconfigPath, []byte(newContent), 0644)
	}

	lines := strings.Split(string(content), "\n")
	themeFound := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "theme=") {
			lines[i] = "theme=" + kvTheme
			themeFound = true
			break
		}
	}

	if !themeFound {
		if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
			lines = []string{"[General]", "theme=" + kvTheme}
		} else {
			lines = append(lines, "theme="+kvTheme)
		}
	}

	return os.WriteFile(kvconfigPath, []byte(strings.Join(lines, "\n")), 0644)
}

func reloadProcesses() {
	_ = exec.Command("hyprctl", "reload").Run()
	_ = exec.Command("killall", "-SIGUSR2", "waybar").Run()
}
