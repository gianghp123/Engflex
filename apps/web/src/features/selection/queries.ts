import { useMutation } from "@tanstack/react-query";
import { translateSelection } from "#/features/selection/service";

export { translateSelection };

export function useTranslateSelection() {
	return useMutation({ mutationFn: translateSelection });
}
