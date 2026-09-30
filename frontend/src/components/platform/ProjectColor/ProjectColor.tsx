import { ColorPicker } from '@/components/primitive';
import type { ColorOption, ColorPickerProps } from '@/components/primitive';
import type { ProjectColor } from '@/lib/api';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/**
 * The ten colours a project can have, in the server's order, each with its
 * token and its name. The class names are written out whole so Tailwind finds
 * them.
 */
const palette: Record<ProjectColor, { swatch: string; label: () => string }> = {
  red: { swatch: 'bg-project-red', label: () => m.project_color_red() },
  orange: { swatch: 'bg-project-orange', label: () => m.project_color_orange() },
  amber: { swatch: 'bg-project-amber', label: () => m.project_color_amber() },
  lime: { swatch: 'bg-project-lime', label: () => m.project_color_lime() },
  green: { swatch: 'bg-project-green', label: () => m.project_color_green() },
  teal: { swatch: 'bg-project-teal', label: () => m.project_color_teal() },
  sky: { swatch: 'bg-project-sky', label: () => m.project_color_sky() },
  blue: { swatch: 'bg-project-blue', label: () => m.project_color_blue() },
  violet: { swatch: 'bg-project-violet', label: () => m.project_color_violet() },
  pink: { swatch: 'bg-project-pink', label: () => m.project_color_pink() },
};

const projectColors = Object.keys(palette) as ProjectColor[];

/** A colour for a new project, which the create dialog starts from. */
function randomProjectColor(): ProjectColor {
  return projectColors[Math.floor(Math.random() * projectColors.length)];
}

/** A project's colour square, so a switch is recognisable before the name is read. */
function ProjectChip({ color, className }: { color: ProjectColor; className?: string }) {
  return (
    <span
      data-slot="project-chip"
      aria-hidden="true"
      className={cn('inline-block size-3 shrink-0 rounded-sm', palette[color].swatch, className)}
    />
  );
}

type ProjectColorPickerProps = Omit<ColorPickerProps<ProjectColor>, 'options'>;

/** The `ColorPicker` over the project palette. */
function ProjectColorPicker(props: ProjectColorPickerProps) {
  const options: ColorOption<ProjectColor>[] = projectColors.map((value) => ({
    value,
    label: palette[value].label(),
    swatch: palette[value].swatch,
  }));
  return <ColorPicker<ProjectColor> options={options} {...props} />;
}

export { ProjectChip, ProjectColorPicker, projectColors, randomProjectColor };
export type { ProjectColorPickerProps };
