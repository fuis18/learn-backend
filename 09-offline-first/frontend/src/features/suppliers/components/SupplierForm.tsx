import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useFormDialog } from "@/components/FormDialog";
import { getErrorMessage } from "@/lib/errors";

import {
  supplierSchema,
  type Supplier,
  type SupplierFormInput,
  type SupplierFormValues,
} from "../types/suppliers.types";
import { useCreateSupplier, useUpdateSupplier } from "../hooks/useSuppliers";

interface SupplierFormProps {
  supplier?: Supplier;
}

/** Create/edit form for a supplier (react-hook-form + zod, like the
 * inventory/product forms). */
const SupplierForm = ({ supplier }: SupplierFormProps) => {
  const { close, show } = useFormDialog();
  const create = useCreateSupplier();
  const update = useUpdateSupplier();
  const isEdit = !!supplier;

  const form = useForm<SupplierFormInput, unknown, SupplierFormValues>({
    resolver: zodResolver(supplierSchema),
    defaultValues: {
      name: supplier?.name ?? "",
      contact_email: supplier?.contact_email ?? "",
      phone: supplier?.phone ?? "",
    },
  });

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const onSubmit = async (data: SupplierFormValues) => {
    try {
      const parsed = supplierSchema.parse(data);

      if (isEdit && supplier) {
        await update.mutateAsync({ id: supplier.id, input: parsed });
        show({
          variant: "success",
          title: "Supplier updated",
          description: "The changes were saved successfully.",
        });
      } else {
        await create.mutateAsync(parsed);
        show({
          variant: "success",
          title: "Supplier created",
          description: "The supplier was added successfully.",
        });
      }

      close();
    } catch (err) {
      show({
        variant: "error",
        title: isEdit ? "Error updating" : "Error during creation",
        description: getErrorMessage(err, "The supplier could not be saved"),
      });
    }
  };

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4 mt-2">
      <div className="flex gap-1 flex-col">
        <Label htmlFor="supplier-name">Name</Label>
        <Input
          id="supplier-name"
          placeholder="e.g. Distribuidora Andina"
          {...form.register("name")}
        />
        {form.formState.errors.name && (
          <p className="text-destructive text-sm">
            {form.formState.errors.name.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="supplier-email">Contact email</Label>
        <Input
          id="supplier-email"
          type="email"
          placeholder="sales@example.com"
          {...form.register("contact_email")}
        />
        {form.formState.errors.contact_email && (
          <p className="text-destructive text-sm">
            {form.formState.errors.contact_email.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="supplier-phone">Phone</Label>
        <Input
          id="supplier-phone"
          placeholder="Optional"
          {...form.register("phone")}
        />
        {form.formState.errors.phone && (
          <p className="text-destructive text-sm">
            {form.formState.errors.phone.message}
          </p>
        )}
      </div>

      <Button type="submit" disabled={isDisabled}>
        {isEdit ? "Save changes" : "Create"}
      </Button>
    </form>
  );
};

export default SupplierForm;
