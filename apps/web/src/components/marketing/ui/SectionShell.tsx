import React from "react";

type SectionTone = "paper" | "white" | "recessed" | "ink";

const TONE_CLASSES: Record<SectionTone, string> = {
  paper: "bg-[#F7F5F0] text-[#141413]",
  white: "bg-white text-[#141413]",
  recessed: "bg-[#EFECE4] text-[#141413]",
  ink: "bg-[#111315] text-[#F4F2EC]",
};

export function SectionShell({
  id,
  tone = "paper",
  bordered = true,
  className = "",
  innerClassName = "",
  children,
}: {
  id?: string;
  tone?: SectionTone;
  bordered?: boolean;
  className?: string;
  innerClassName?: string;
  children: React.ReactNode;
}) {
  const borderClass =
    tone === "ink" ? "border-t border-[#262B32]" : "border-t border-[#DAD4C8]";

  return (
    <section
      id={id}
      className={`${TONE_CLASSES[tone]} ${bordered ? borderClass : ""} ${className}`}
    >
      <div className={`mx-auto max-w-7xl px-5 py-16 sm:px-8 sm:py-24 ${innerClassName}`}>
        {children}
      </div>
    </section>
  );
}
