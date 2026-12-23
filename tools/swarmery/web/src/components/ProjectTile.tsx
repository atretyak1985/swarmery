// The square mark of a project: its first letter, capital, on the project's color.
// Decorative — the project's name always stands beside it.

import { useProjectColor } from '../lib/projectColors';
import { projectInitial } from '../lib/format';

export function ProjectTile({
  slug,
  label,
  className = 'h-[18px] w-[18px] rounded-[4px] text-[11px]',
}: {
  slug: string;
  /** The name shown beside the tile; its first letter is the mark. */
  label: string;
  /** Size, corner and letter size. */
  className?: string;
}): JSX.Element {
  const colorFor = useProjectColor();
  return (
    <span
      aria-hidden="true"
      className={`grid shrink-0 place-items-center font-mono leading-none font-bold text-white ${className}`}
      // The palette is made for text on dark; darkened, it carries a white letter
      // in both themes, yellow and lime included.
      style={{ backgroundColor: `color-mix(in srgb, ${colorFor(slug)} 62%, black)` }}
    >
      {projectInitial(label)}
    </span>
  );
}
