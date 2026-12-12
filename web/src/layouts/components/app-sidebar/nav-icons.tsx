import { IconFontFill } from '@/components/icon-font';

type NavIconProps = { className?: string };

export function ContextIcon({ className }: NavIconProps) {
  return <IconFontFill name="context" className={className} />;
}

export function ModelIcon({ className }: NavIconProps) {
  return <IconFontFill name="models" className={className} />;
}
