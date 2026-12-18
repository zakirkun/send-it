"use client";

import { useState } from "react";
import { ChevronDownIcon } from "./Icons";

export interface AccordionEntry {
  id: string;
  title: string;
  content: string;
}

export function Accordion({
  items,
  defaultOpenId,
}: {
  items: AccordionEntry[];
  defaultOpenId?: string;
}) {
  const [openId, setOpenId] = useState<string | null>(defaultOpenId ?? items[0]?.id ?? null);

  return (
    <div className="divide-y divide-[#DAD4C8] border-y border-[#DAD4C8]">
      {items.map((item) => {
        const isOpen = openId === item.id;
        return (
          <div key={item.id}>
            <button
              type="button"
              aria-expanded={isOpen}
              aria-controls={`acc-panel-${item.id}`}
              id={`acc-trigger-${item.id}`}
              onClick={() => setOpenId(isOpen ? null : item.id)}
              className="flex w-full items-center justify-between gap-4 py-5 text-left text-base font-medium text-[#141413] transition-colors duration-150 hover:text-[#047857]"
            >
              <span>{item.title}</span>
              <ChevronDownIcon
                className={`h-4 w-4 shrink-0 text-[#524F48] transition-transform duration-200 ${
                  isOpen ? "rotate-180 text-[#047857]" : ""
                }`}
              />
            </button>
            {isOpen && (
              <div
                id={`acc-panel-${item.id}`}
                role="region"
                aria-labelledby={`acc-trigger-${item.id}`}
                className="pb-6 pr-8 text-sm leading-relaxed text-[#524F48] max-w-[68ch]"
              >
                {item.content}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
