import Link from "next/link";
import React from "react";

type ButtonVariant = "primary" | "secondary" | "ghost" | "inkPrimary" | "inkSecondary";
type ButtonSize = "sm" | "md" | "lg";

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary:
    "bg-[#141413] text-[#F7F5F0] hover:bg-[#2A2926] border border-[#141413]",
  secondary:
    "bg-white text-[#141413] border border-[#BFB8A8] hover:border-[#141413] hover:bg-[#F7F5F0]",
  ghost:
    "bg-transparent text-[#524F48] hover:text-[#141413] border border-transparent hover:bg-[#EFECE4]",
  inkPrimary:
    "bg-[#10B981] text-[#090B0C] font-semibold hover:bg-[#34D399] border border-[#10B981]",
  inkSecondary:
    "bg-[#171A1E] text-[#F4F2EC] border border-[#343A44] hover:border-[#6B7280] hover:bg-[#1E2228]",
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: "px-3.5 py-2 text-xs",
  md: "px-4 py-2.5 text-sm",
  lg: "px-5 py-3 text-sm",
};

export function ButtonLink({
  href,
  variant = "primary",
  size = "md",
  className = "",
  children,
}: {
  href: string;
  variant?: ButtonVariant;
  size?: ButtonSize;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      className={`mk-pressable inline-flex items-center justify-center gap-2 rounded-lg font-medium tracking-[-0.01em] ${VARIANT_CLASSES[variant]} ${SIZE_CLASSES[size]} ${className}`}
    >
      {children}
    </Link>
  );
}
