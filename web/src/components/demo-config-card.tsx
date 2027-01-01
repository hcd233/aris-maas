"use client";

import { useState } from "react";
import { useApiResource } from "@/hooks/use-api-resource";
import { api } from "@/lib/api-client";
import { showErrorToast } from "@/lib/api-error-handler";
import { DEMO_MODULES, normalizeDemoModules } from "@/lib/demo-modules";
import { useT } from "@/lib/i18n";
import type { DemoConfig, DemoModule } from "@/lib/types";
import { SaveButton } from "@/components/shared/save-button";
import { Button } from "@/components/ui/button";
import { GlassCheckbox } from "@/components/glass/choice";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel, FieldLegend, FieldSet, FieldTitle } from "@/components/ui/field";
import { Switch } from "@/components/ui/switch";

export interface DemoConfigLocalState {
  base: DemoConfig | null | undefined;
  value: DemoConfig | null;
}

// 以函数式 prev 计算最新本地草稿再应用 next；值未变时返回 prev 原引用，保住保存回执的身份比较。
export function applyDemoConfigDraft(
  prev: DemoConfigLocalState,
  fetched: DemoConfig | null | undefined,
  next: (current: DemoConfig | null) => DemoConfig | null,
  submitted?: DemoConfigLocalState,
): DemoConfigLocalState {
  // 回执只属于提交时的本地状态。先校验身份，避免用旧请求的 fetched 重置新草稿。
  if (submitted && prev !== submitted) return prev;
  const current = prev.base === fetched ? prev.value : (fetched ?? null);
  const value = next(current);
  if (value === current && prev.base === fetched) return prev;
  return { base: fetched, value };
}

/** Demo 演示配置卡片：admin 配置 demo 登录开关与开放模块 */
export function DemoConfigCard() {
  const t = useT();
  const {
    data: fetched,
    error,
    reload,
  } = useApiResource<DemoConfig | null>(
    "demo-config",
    async () => {
      const rsp = await api.getDemoConfig();
      return rsp.config
        ? { ...rsp.config, modules: normalizeDemoModules(rsp.config.modules) }
        : null;
    },
    { onError: (err) => showErrorToast(err, { title: t("demo.load_error") }) },
  );
  // 本地开关修改只在尚未被新一次拉取结果替换时生效；保存与勾选都基于同一 config 引用
  const [local, setLocal] = useState<DemoConfigLocalState>({ base: undefined, value: null });
  const config = local.base === fetched ? local.value : (fetched ?? null);
  const loadFailed = error !== undefined;
  const updateConfig = (next: (prev: DemoConfig | null) => DemoConfig | null) => {
    setLocal((prev) => applyDemoConfigDraft(prev, fetched, next));
  };

  const toggleModule = (module: DemoModule, open: boolean) => {
    updateConfig((prev) => {
      if (!prev) return prev;
      const modules = open
        ? [...new Set([...prev.modules, module])]
        : prev.modules.filter((m) => m !== module);
      return { ...prev, modules };
    });
  };

  async function saveConfig(draft: DemoConfig) {
    const { loginEnabled, modules } = draft;
    const rsp = await api.updateDemoConfig({ config: { loginEnabled, modules } });
    if (!rsp.config) return;
    const saved = { ...rsp.config, modules: normalizeDemoModules(rsp.config.modules) };
    setLocal((prev) => applyDemoConfigDraft(prev, fetched, () => saved, local));
    return saved;
  }

  if (!config) {
    if (!loadFailed) return null;
    return (
      <Card>
        <CardHeader>
          <CardTitle className="font-display">{t("demo.config_title")}</CardTitle>
        </CardHeader>
        <CardContent className="flex items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground">{t("demo.load_error")}</p>
          <Button variant="outline" size="sm" onClick={reload}>
            {t("common.retry")}
          </Button>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="font-display">{t("demo.config_title")}</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-5">
        <p className="text-sm text-muted-foreground">{t("demo.config_desc")}</p>

        <Field orientation="horizontal" className="w-auto">
          <Switch
            id="demo-login-enabled"
            checked={config.loginEnabled}
            onCheckedChange={(checked) =>
              updateConfig((prev) => (prev ? { ...prev, loginEnabled: checked } : prev))
            }
          />
          <FieldLabel htmlFor="demo-login-enabled" className="min-w-20">
            {t("demo.login_enabled")}
          </FieldLabel>
        </Field>

        <FieldSet>
          <FieldLegend variant="label">{t("demo.modules")}</FieldLegend>
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {DEMO_MODULES.map((module) => (
              <FieldLabel key={module} htmlFor={`demo-module-${module}`}>
                <Field orientation="horizontal">
                  <GlassCheckbox
                    id={`demo-module-${module}`}
                    checked={config.modules.includes(module)}
                    onCheckedChange={(checked) => toggleModule(module, checked)}
                  />
                  <FieldTitle>{t(`demo.module_${module}`)}</FieldTitle>
                </Field>
              </FieldLabel>
            ))}
          </div>
        </FieldSet>

        <div className="flex justify-end">
          <SaveButton
            value={config}
            onSave={saveConfig}
            label={t("demo.save")}
            successMessage={t("demo.save_success")}
            errorTitle={t("demo.save_error")}
          />
        </div>
      </CardContent>
    </Card>
  );
}
