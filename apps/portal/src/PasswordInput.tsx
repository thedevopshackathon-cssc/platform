import { useState } from 'react';
import { Eye, EyeSlash } from '@phosphor-icons/react';

type PasswordInputProps = {
  id: string;
  placeholder: string;
  value: string;
  autoComplete: 'current-password' | 'new-password';
  onChange: (value: string) => void;
};

// A password box with an eye that shows what was typed. The label is for screen readers; the placeholder is for everyone else.
export function PasswordInput({
  id,
  placeholder,
  value,
  autoComplete,
  onChange,
}: PasswordInputProps)
{
  const [shown, setShown] = useState(false);

  return (
    <div className="portal-login__password">
      <label className="ak-visually-hidden" htmlFor={id}>
        {placeholder}
      </label>
      <input id={id} className="portal-login__input" type={shown ? 'text' : 'password'} placeholder={placeholder} autoComplete={autoComplete} value={value} onChange={(event) => onChange(event.target.value)} required />
      <button type="button" className="portal-login__eye" aria-label={shown ? 'Hide password' : 'Show password'} aria-pressed={shown} onClick={() => setShown((value) => !value)}>
        {shown ? <EyeSlash size={22} aria-hidden="true" /> : <Eye size={22} aria-hidden="true" />}
      </button>
    </div>
  );
}
