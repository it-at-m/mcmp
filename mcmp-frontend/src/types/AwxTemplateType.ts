// Mirrors the backend enum de.muenchen.mcmp.action.AwxTemplateType
export type AwxTemplateType = "template" | "workflow";

// Select options shared by action and AWX config forms
export const awxTemplateTypeOptions: {
  title: string;
  value: AwxTemplateType;
}[] = [
  { title: "Job-Template", value: "template" },
  { title: "Workflow-Template", value: "workflow" },
];
