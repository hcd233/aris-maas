import type { Metadata } from "next";
import { Source_Serif_4 } from "next/font/google";
import localFont from "next/font/local";
import { AuthProvider } from "@/lib/auth-context";
import { I18nProvider } from "@/lib/i18n";
import { THEME_INIT_SCRIPT, ThemeProvider } from "@/lib/theme";
import { MOTION_TIER_INIT_SCRIPT } from "@/lib/motion/tier";
import { HtmlLangUpdater } from "@/components/html-lang-updater";
import { Toaster } from "@/components/ui/sonner";
import { InteractionLayer } from "@/components/motion/interaction-layer";
import { SweepRouteWatcher } from "@/components/motion/sweep-route-watcher";
import "misans/lib/Normal/MiSans-Regular.min.css";
import "misans/lib/Normal/MiSans-Medium.min.css";
import "misans/lib/Normal/MiSans-Demibold.min.css";
import "./globals.css";

const maple = localFont({
  src: "../../node_modules/@fontsource-variable/maple-mono/files/maple-mono-latin-wght-normal.woff2",
  variable: "--font-maple",
  weight: "100 800",
  display: "swap",
  adjustFontFallback: false,
});

const sourceSerif = Source_Serif_4({
  variable: "--font-source-serif",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "Aris MaaS",
  description: "Management interface for Aris MaaS",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`h-full antialiased ${maple.variable} ${sourceSerif.variable}`}
      suppressHydrationWarning
    >
      <body className="min-h-full flex flex-col">
        {/* Raw inline script: runs synchronously during HTML parsing as
            the first element of <body>, before any visible content is
            parsed/painted, so [data-theme] is correct on first paint
            and there is no light→dark flash on full-page loads (login
            OAuth flow). Do NOT switch to next/script — its
            beforeInteractive strategy is deferred via the __next_s
            queue and only runs after the React bundle loads. The second
            script writes [data-motion-tier] (lib/motion/tier.ts). Keep
            them separate: THEME_INIT_SCRIPT comes from a "use client"
            module, so in this server component it is a client reference
            that only resolves when passed as a prop as-is — string
            concatenation would stringify the reference proxy instead. */}
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
        <script dangerouslySetInnerHTML={{ __html: MOTION_TIER_INIT_SCRIPT }} />
        <I18nProvider>
          <ThemeProvider>
            <HtmlLangUpdater />
            <AuthProvider>{children}</AuthProvider>
            <SweepRouteWatcher />
            <InteractionLayer />
            <Toaster />
          </ThemeProvider>
        </I18nProvider>
      </body>
    </html>
  );
}
