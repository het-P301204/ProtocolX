"use client";

import * as React from "react";
import { Moon, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useStoredString, writeStorage } from "@/lib/hooks";

export type Theme = "dark" | "light";
const KEY = "px-theme";

export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
  writeStorage(KEY, t);
}

/** Current theme, kept in sync across components and tabs. Server render assumes dark. */
export function useTheme(): Theme {
  return useStoredString(KEY) === "light" ? "light" : "dark";
}

/** Inline script to set the theme before paint (avoids a flash). */
export const themeInitScript = `try{var t=localStorage.getItem('${KEY}');document.documentElement.dataset.theme=t==='light'?'light':'dark'}catch(e){document.documentElement.dataset.theme='dark'}`;

export function ThemeToggle() {
  const theme = useTheme();
  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label={theme === "dark" ? "Switch to light theme" : "Switch to dark theme"}
      onClick={() => {
        const next = theme === "dark" ? "light" : "dark";
        applyTheme(next);
      }}
    >
      {theme === "dark" ? <Sun aria-hidden /> : <Moon aria-hidden />}
    </Button>
  );
}
