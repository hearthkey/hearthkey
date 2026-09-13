/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ shown: NonNullable<unknown>, total: NonNullable<unknown> }} Secrets_Count_FilteredInputs */

const en_secrets_count_filtered = /** @type {(inputs: Secrets_Count_FilteredInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`${i?.shown} of ${i?.total} keys`)
};

const en_xa2_secrets_count_filtered = /** @type {(inputs: Secrets_Count_FilteredInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[${i?.shown} òƒ ${i?.total} ķèýš ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "{shown} of {total} keys" |
*
* @param {Secrets_Count_FilteredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count_filtered = /** @type {((inputs: Secrets_Count_FilteredInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Count_FilteredInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_count_filtered(inputs)
	return en_secrets_count_filtered(inputs)
});