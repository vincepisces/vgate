import type { ComponentProps, ReactNode } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { cva, type VariantProps } from "class-variance-authority";
import { twMerge } from "tailwind-merge";
import { clsx } from "clsx";
const styles = cva(
  "inline-flex items-center justify-center gap-2 rounded-lg font-medium transition-colors disabled:opacity-50 disabled:pointer-events-none focus-visible:ring-2 focus-visible:ring-blue-300",
  {
    variants: {
      variant: {
        primary: "bg-[#2861ed] text-white hover:bg-blue-700",
        secondary:
          "bg-white text-slate-700 border border-slate-200 hover:bg-slate-50",
        danger: "bg-red-600 hover:bg-red-700 text-white",
        ghost: "hover:bg-slate-100 text-slate-600",
      },
      size: { md: "h-10 px-4 text-sm", sm: "h-9 px-4 text-sm", icon: "size-9" },
    },
    defaultVariants: { variant: "primary", size: "md" },
  },
);
export function Button({
  variant,
  size,
  className,
  ...props
}: ComponentProps<"button"> & VariantProps<typeof styles>) {
  return (
    <button
      className={twMerge(clsx(styles({ variant, size }), className))}
      {...props}
    />
  );
}
export function Modal({
  title,
  children,
  close,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
}) {
  return (
    <Dialog.Root open onOpenChange={(open) => !open && close()}>
      <Dialog.Portal>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="modal" aria-describedby={undefined}>
          <div className="row mb-5">
            <Dialog.Title className="font-semibold text-xl">
              {title}
            </Dialog.Title>
            <Dialog.Close aria-label="关闭">
              <X size={20} />
            </Dialog.Close>
          </div>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
