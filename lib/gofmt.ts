/** The Go formatter compiled to WebAssembly; loaded only on first use. */
export interface FormatResult {
  formatted: string;
  changed: boolean;
  error?: string;
}

let formatter: Promise<typeof import("@wasm-fmt/gofmt/web")> | undefined;

export async function formatGo(source: string): Promise<FormatResult> {
  if (!source.trim()) return { formatted: source, changed: false };
  try {
    formatter ??= import("@wasm-fmt/gofmt/web").then(async (module) => {
      await module.default();
      return module;
    }).catch((error) => {
      formatter = undefined;
      throw error;
    });
    const { format } = await formatter;
    const formatted = format(source);
    return { formatted, changed: formatted !== source };
  } catch (error) {
    return { formatted: source, changed: false, error: error instanceof Error ? error.message : String(error) };
  }
}
