/// <reference types="vite/client" />

interface HTMLWebViewElement extends HTMLElement {}

interface Window {
  _wails?: {
    environment?: {
      OS?: string;
      Arch?: string;
      Debug?: boolean;
    };
  };
}
