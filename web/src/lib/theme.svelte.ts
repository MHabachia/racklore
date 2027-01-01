class Theme {
	light = $state(document.documentElement.dataset.theme === 'light');

	/** Wechselt die Darstellung, ohne sie zu merken. */
	show(light: boolean) {
		this.light = light;
		document.documentElement.dataset.theme = light ? 'light' : 'dark';
	}

	toggle() {
		this.show(!this.light);
		try {
			localStorage.setItem('racklore-theme', this.light ? 'light' : 'dark');
		} catch {
			// Ohne Speicher gilt die Wahl bis zum Neuladen.
		}
	}
}
export const theme = new Theme();
