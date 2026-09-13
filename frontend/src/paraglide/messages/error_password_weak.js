/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ min: NonNullable<unknown>, max: NonNullable<unknown> }} Error_Password_WeakInputs */

const en_error_password_weak = /** @type {(inputs: Error_Password_WeakInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`A password is ${i?.min} to ${i?.max} characters.`)
};

const en_xa2_error_password_weak = /** @type {(inputs: Error_Password_WeakInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[À þàššŵòŕð ìš ${i?.min} ťò ${i?.max} çĥàŕàçťèŕš. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A password is {min} to {max} characters." |
*
* @param {Error_Password_WeakInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_password_weak = /** @type {((inputs: Error_Password_WeakInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Password_WeakInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_password_weak(inputs)
	return en_error_password_weak(inputs)
});