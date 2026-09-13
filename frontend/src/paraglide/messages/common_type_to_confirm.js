/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ value: NonNullable<unknown> }} Common_Type_To_ConfirmInputs */

const en_common_type_to_confirm = /** @type {(inputs: Common_Type_To_ConfirmInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Type <value>${i?.value}</value> to confirm.`)
};

const en_xa2_common_type_to_confirm = /** @type {(inputs: Common_Type_To_ConfirmInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ťýþè <value>${i?.value}</value> ťò çòñƒìŕɱ. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Type <value>{value}</value> to confirm." |
*
* @param {Common_Type_To_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_type_to_confirm = /** @type {((inputs: Common_Type_To_ConfirmInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Common_Type_To_ConfirmInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_common_type_to_confirm(inputs)
	return en_common_type_to_confirm(inputs)
});